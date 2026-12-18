CREATE TABLE IF NOT EXISTS billing_credit_balances (
    organization_id UUID PRIMARY KEY REFERENCES billing_accounts(organization_id) ON DELETE RESTRICT,
    prepaid_micros BIGINT NOT NULL DEFAULT 0,
    monthly_micros BIGINT NOT NULL DEFAULT 0,
    monthly_expires_at TIMESTAMPTZ,
    last_grant_end TIMESTAMPTZ,
    paid_subscription_id TEXT REFERENCES billing_subscriptions(paddle_subscription_id),
    paid_price_id TEXT,
    prepaid_debt BIGINT NOT NULL DEFAULT 0 CHECK (prepaid_debt >= 0),
    monthly_debt BIGINT NOT NULL DEFAULT 0 CHECK (monthly_debt >= 0),
    threshold_micros BIGINT NOT NULL DEFAULT 5000000 CHECK (threshold_micros >= 0),
    recharge_micros BIGINT NOT NULL DEFAULT 0 CHECK (recharge_micros >= 0),
    recharge_limit_micros BIGINT NOT NULL DEFAULT 0 CHECK (recharge_limit_micros >= 0),
    recharge_subscription_id TEXT REFERENCES billing_subscriptions(paddle_subscription_id),
    max_call_seconds INTEGER NOT NULL DEFAULT 0 CHECK (max_call_seconds BETWEEN 0 AND 86400),
    daily_limit_micros BIGINT NOT NULL DEFAULT 0 CHECK (daily_limit_micros >= 0),
    daily_spent_micros BIGINT NOT NULL DEFAULT 0 CHECK (daily_spent_micros >= 0),
    usage_day DATE NOT NULL DEFAULT (now() AT TIME ZONE 'UTC')::date,
    usage_limit_micros BIGINT NOT NULL DEFAULT 0 CHECK (usage_limit_micros >= 0),
    usage_month DATE NOT NULL DEFAULT (date_trunc('month', now() AT TIME ZONE 'UTC')::date),
    spent_micros BIGINT NOT NULL DEFAULT 0 CHECK (spent_micros >= 0),
    low_balance BOOLEAN NOT NULL DEFAULT false,
    ledger_mismatch BOOLEAN NOT NULL DEFAULT false,
    checked_at TIMESTAMPTZ,
    audited_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT chk_billing_recharge_budget CHECK (
        recharge_subscription_id IS NULL OR (
            recharge_micros >= 10000000 AND recharge_micros > threshold_micros
            AND recharge_limit_micros >= recharge_micros
        )
    ),
    CONSTRAINT chk_billing_credit_balances_nonnegative CHECK (
        prepaid_micros >= 0 AND monthly_micros >= 0
    ),
    CONSTRAINT chk_billing_credit_balances_monthly_expiry CHECK (
        monthly_micros = 0 OR monthly_expires_at IS NOT NULL
    )
);

CREATE TRIGGER set_billing_credit_balances_updated_at
BEFORE UPDATE ON billing_credit_balances
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();

CREATE INDEX IF NOT EXISTS idx_billing_wallet_scan
    ON billing_credit_balances (checked_at NULLS FIRST, organization_id);

-- Operator controls are independent of customer balances. A NULL ceiling is
-- unlimited. A zero ceiling blocks new commitments. Rates are USD micros.
CREATE TABLE billing_traffic_policies (
    scope TEXT PRIMARY KEY CHECK (scope = 'global' OR scope LIKE 'org:%' OR scope LIKE 'provider:%'),
    suspended BOOLEAN NOT NULL DEFAULT false,
    max_seconds INTEGER CHECK (max_seconds BETWEEN 1 AND 86400),
    daily_micros BIGINT CHECK (daily_micros >= 0),
    monthly_micros BIGINT CHECK (monthly_micros >= 0),
    setup_micros BIGINT CHECK (setup_micros >= 0),
    second_micros BIGINT CHECK (second_micros >= 0)
);

INSERT INTO billing_traffic_policies (scope) VALUES ('global');

CREATE TABLE billing_traffic_totals (
    scope TEXT NOT NULL,
    period TEXT NOT NULL CHECK (period IN ('day','month')),
    starts_on DATE NOT NULL,
    committed_micros BIGINT NOT NULL CHECK (committed_micros >= 0),
    PRIMARY KEY (scope, period, starts_on)
);

CREATE TABLE billing_traffic_commitments (
    operation_id UUID NOT NULL,
    stage TEXT NOT NULL,
    organization_id UUID NOT NULL REFERENCES organizations(id),
    call_id UUID,
    provider TEXT NOT NULL,
    committed_micros BIGINT NOT NULL CHECK (committed_micros >= 0),
    deadline TIMESTAMPTZ NOT NULL,
    funded_until TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (operation_id, stage)
);

CREATE INDEX billing_traffic_by_call ON billing_traffic_commitments (call_id);
CREATE INDEX calls_live_traffic ON calls (created_at) WHERE ended_at IS NULL;

CREATE FUNCTION reserve_traffic_budget(
    account TEXT, supplier TEXT, quote BIGINT, observed TIMESTAMPTZ, until_at TIMESTAMPTZ
) RETURNS VOID LANGUAGE plpgsql AS $$
DECLARE
    policy RECORD;
    window_name TEXT;
    window_limit BIGINT;
    window_start DATE;
BEGIN
    -- Reserve a conservative upper bound in every UTC window touched, once
    -- per window. Always acquire global counters before tenant and provider.
    FOR policy IN
        SELECT k.scope, p.daily_micros, p.monthly_micros
        FROM unnest(ARRAY['global', account, supplier]) WITH ORDINALITY AS k(scope, ord)
        LEFT JOIN billing_traffic_policies p ON p.scope = k.scope ORDER BY k.ord
    LOOP
        FOREACH window_name IN ARRAY ARRAY['day','month'] LOOP
            window_limit := CASE window_name WHEN 'day' THEN policy.daily_micros ELSE policy.monthly_micros END;
            IF window_limit = 0 OR quote > window_limit THEN
                RAISE EXCEPTION 'infrastructure budget exhausted' USING ERRCODE = 'K0001';
            END IF;
            CONTINUE WHEN quote = 0;
            FOR window_start IN
                SELECT DISTINCT date_trunc(window_name, instant AT TIME ZONE 'UTC')::date
                FROM unnest(ARRAY[observed, CASE WHEN isfinite(until_at) THEN until_at - interval '1 microsecond' ELSE observed END]) AS instant ORDER BY 1
            LOOP
                INSERT INTO billing_traffic_totals AS t VALUES (policy.scope, window_name, window_start, quote)
                ON CONFLICT (scope, period, starts_on) DO UPDATE
                SET committed_micros = t.committed_micros + quote
                WHERE window_limit IS NULL OR t.committed_micros <= window_limit - quote;
                IF NOT FOUND THEN
                    RAISE EXCEPTION 'infrastructure budget exhausted' USING ERRCODE = 'K0001';
                END IF;
            END LOOP;
        END LOOP;
    END LOOP;
END;
$$;

-- An exception rolls back every scope, including earlier stages in the same
-- transaction. No provider I/O is allowed while holding the counter locks.
CREATE FUNCTION commit_traffic(
    org UUID, operation UUID, call_ref UUID, phase TEXT, vendor TEXT, origin_time TIMESTAMPTZ
) RETURNS INTEGER LANGUAGE plpgsql AS $$
DECLARE
    account TEXT := 'org:' || org;
    supplier TEXT := 'provider:' || vendor;
    observed TIMESTAMPTZ := clock_timestamp();
    deadline_at TIMESTAMPTZ;
    duration INTEGER;
    quote BIGINT;
    funded TIMESTAMPTZ;
    rate BIGINT;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM organizations WHERE id = org AND status = 'active' AND deleted_at IS NULL)
       OR NOT EXISTS (SELECT 1 FROM billing_traffic_policies WHERE scope = 'global') THEN
        RAISE EXCEPTION 'traffic disabled' USING ERRCODE = 'K0001';
    END IF;

    SELECT min(max_seconds) INTO duration FROM billing_traffic_policies
    WHERE scope IN ('global', account, supplier);
    SELECT LEAST(duration, (
        SELECT NULLIF(max_call_seconds, 0) FROM billing_credit_balances WHERE organization_id = org
    )) INTO duration;
    IF phase = 'turn' THEN
        duration := LEAST(duration, 600);
    END IF;
    deadline_at := COALESCE(origin_time + duration * interval '1 second', 'infinity'::timestamptz);
    IF deadline_at <= observed OR EXISTS (
        SELECT 1 FROM billing_traffic_policies WHERE scope IN ('global', account, supplier) AND suspended
    ) THEN
        RAISE EXCEPTION 'traffic suspended or expired' USING ERRCODE = 'K0001';
    END IF;

    -- Open-ended calls reserve one minute at a time. Only setup is charged once.
    SELECT setup_micros + second_micros * COALESCE(duration, 60), second_micros INTO quote, rate
    FROM billing_traffic_policies WHERE scope = supplier;
    IF quote IS NULL AND EXISTS (
        SELECT 1 FROM billing_traffic_policies WHERE scope IN ('global', account, supplier)
          AND (daily_micros IS NOT NULL OR monthly_micros IS NOT NULL)
    ) THEN
        RAISE EXCEPTION 'missing infrastructure quote' USING ERRCODE = 'K0001';
    END IF;
    quote := COALESCE(quote, 0);

    funded := CASE WHEN duration IS NULL AND rate > 0 THEN observed + interval '60 seconds'
                   ELSE deadline_at END;
    INSERT INTO billing_traffic_commitments
        (operation_id, stage, organization_id, call_id, provider, committed_micros, deadline, funded_until)
    VALUES (operation, phase, org, call_ref, supplier, quote, deadline_at, funded);

    PERFORM reserve_traffic_budget(account, supplier, quote, observed, funded);
    RETURN COALESCE(duration, 0);
END;
$$;

-- Keep the original deadline even if an operator relaxes the policy later.
CREATE FUNCTION traffic_live(org UUID, call_ref UUID) RETURNS BOOLEAN LANGUAGE sql STABLE AS $$
    SELECT EXISTS (
        SELECT 1 FROM calls c
        WHERE c.id = call_ref AND c.organization_id = org AND c.ended_at IS NULL
          AND NOT EXISTS (
              SELECT 1 FROM billing_credit_balances
              WHERE organization_id = org AND max_call_seconds > 0
                AND c.created_at + max_call_seconds * interval '1 second' <= statement_timestamp()
          )
          AND EXISTS (SELECT 1 FROM billing_traffic_policies WHERE scope = 'global')
          AND NOT EXISTS (
              SELECT 1 FROM billing_traffic_policies p
              WHERE (p.scope IN ('global', 'org:' || org) OR p.scope IN (
                  SELECT provider FROM billing_traffic_commitments WHERE call_id = call_ref
              )) AND (p.suspended OR c.created_at + p.max_seconds * interval '1 second' <= statement_timestamp())
          )
          AND NOT EXISTS (
              SELECT 1 FROM billing_traffic_commitments
              WHERE call_id = call_ref AND LEAST(deadline, funded_until) <= statement_timestamp()
          )
    )
$$;

-- No row means denied. Zero means no configured billing deadline.
CREATE FUNCTION outbound_traffic_seconds(call_ref UUID, trunk UUID, endpoint UUID)
RETURNS SETOF INTEGER LANGUAGE sql STABLE AS $$
    SELECT CASE WHEN isfinite(b.deadline)
        THEN greatest(1, ceil(extract(epoch FROM b.deadline - statement_timestamp())))::int
        ELSE 0 END
    FROM billing_traffic_commitments b
    JOIN calls c ON c.id = b.call_id AND c.organization_id = b.organization_id
    WHERE c.id = call_ref AND c.trunk_id = trunk AND c.trunk_endpoint_id = endpoint
      AND b.stage = 'outbound' AND traffic_live(c.organization_id, c.id)
$$;

-- Called by OpenSIPS before RTPengine allocates a relay. The private adapter
-- carries the database-generated ID into OfferInbound, which checks it again.
CREATE FUNCTION admit_inbound_traffic(trunk UUID, did TEXT)
RETURNS TABLE (admission_id UUID, seconds INTEGER) LANGUAGE plpgsql AS $$
DECLARE
    org UUID;
BEGIN
    SELECT t.organization_id INTO org
    FROM trunks t JOIN phone_numbers n ON n.trunk_id = t.id AND n.organization_id = t.organization_id
    WHERE t.id = trunk AND t.status = 'active' AND t.inbound_enabled
      AND t.direction IN ('inbound', 'bidirectional')
      AND n.number = did AND n.status = 'active' AND n.voice_enabled;
    IF NOT FOUND THEN RETURN; END IF;
    admission_id := gen_random_uuid();
    seconds := commit_traffic(org, admission_id, admission_id, 'inbound', 'inbound', clock_timestamp());
    RETURN NEXT;
END;
$$;

-- The polling transaction locks each expiring commitment before extending it.
-- A refused extension leaves the current paid interval intact.
CREATE INDEX billing_traffic_renewals ON billing_traffic_commitments (funded_until)
    WHERE funded_until < deadline;

CREATE FUNCTION renew_traffic(item billing_traffic_commitments) RETURNS BOOLEAN LANGUAGE plpgsql AS $$
DECLARE
    quote BIGINT;
    next_end TIMESTAMPTZ := item.funded_until + interval '60 seconds';
BEGIN
    SELECT second_micros * 60 INTO quote FROM billing_traffic_policies WHERE scope = item.provider;
    IF quote IS NULL THEN RETURN false; END IF;
    PERFORM reserve_traffic_budget('org:' || item.organization_id, item.provider,
        quote, item.funded_until, next_end);
    UPDATE billing_traffic_commitments
    SET funded_until = next_end, committed_micros = committed_micros + quote
    WHERE operation_id = item.operation_id AND stage = item.stage AND funded_until = item.funded_until;
    IF NOT FOUND THEN RAISE EXCEPTION 'stale traffic renewal' USING ERRCODE = 'K0001'; END IF;
    RETURN true;
EXCEPTION WHEN SQLSTATE 'K0001' THEN
    RETURN false;
END;
$$;
