CREATE TABLE IF NOT EXISTS traffic_commitments (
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

CREATE INDEX IF NOT EXISTS traffic_by_call
    ON traffic_commitments (call_id);

CREATE INDEX IF NOT EXISTS traffic_renewals
    ON traffic_commitments (funded_until)
    WHERE funded_until < deadline;

CREATE INDEX IF NOT EXISTS calls_live_traffic
    ON calls (created_at)
    WHERE ended_at IS NULL;

-- An exception rolls back every scope, including earlier stages in the same
-- transaction. No provider I/O is allowed while holding the counter locks.
CREATE OR REPLACE FUNCTION commit_traffic(
    org UUID,
    operation UUID,
    call_ref UUID,
    phase TEXT,
    vendor TEXT,
    origin_time TIMESTAMPTZ
)
RETURNS INTEGER
LANGUAGE plpgsql
AS $$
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
    IF NOT EXISTS (
        SELECT 1
        FROM organizations
        WHERE id = org
          AND status = 'active'
          AND deleted_at IS NULL
    ) OR NOT EXISTS (
        SELECT 1
        FROM traffic_policies
        WHERE scope = 'global'
    ) THEN
        RAISE EXCEPTION 'traffic disabled' USING ERRCODE = 'K0001';
    END IF;

    SELECT MIN(max_seconds)
    INTO duration
    FROM traffic_policies
    WHERE scope IN ('global', account, supplier);

    SELECT LEAST(duration, (
        SELECT NULLIF(max_call_seconds, 0)
        FROM billing_wallets
        WHERE organization_id = org
    ))
    INTO duration;

    IF phase = 'turn' THEN
        duration := LEAST(duration, 600);
    END IF;

    deadline_at := COALESCE(
        origin_time + duration * INTERVAL '1 second',
        'infinity'::TIMESTAMPTZ
    );

    IF deadline_at <= observed OR EXISTS (
        SELECT 1
        FROM traffic_policies
        WHERE scope IN ('global', account, supplier)
          AND suspended
    ) THEN
        RAISE EXCEPTION 'traffic suspended or expired' USING ERRCODE = 'K0001';
    END IF;

    -- Open-ended calls reserve one minute at a time. Charge setup only once.
    SELECT
        setup_micros + second_micros * COALESCE(duration, 60),
        second_micros
    INTO quote, rate
    FROM traffic_policies
    WHERE scope = supplier;

    IF quote IS NULL AND EXISTS (
        SELECT 1
        FROM traffic_policies
        WHERE scope IN ('global', account, supplier)
          AND (daily_micros IS NOT NULL OR monthly_micros IS NOT NULL)
    ) THEN
        RAISE EXCEPTION 'missing infrastructure quote' USING ERRCODE = 'K0001';
    END IF;

    quote := COALESCE(quote, 0);
    funded := CASE
        WHEN duration IS NULL AND rate > 0 THEN observed + INTERVAL '60 seconds'
        ELSE deadline_at
    END;

    INSERT INTO traffic_commitments (
        operation_id,
        stage,
        organization_id,
        call_id,
        provider,
        committed_micros,
        deadline,
        funded_until
    ) VALUES (
        operation,
        phase,
        org,
        call_ref,
        supplier,
        quote,
        deadline_at,
        funded
    );

    PERFORM reserve_traffic_budget(account, supplier, quote, observed, funded);
    RETURN COALESCE(duration, 0);
END;
$$;

-- Keep the original deadline even if an operator relaxes the policy later.
CREATE OR REPLACE FUNCTION traffic_live(org UUID, call_ref UUID)
RETURNS BOOLEAN
LANGUAGE sql
STABLE
AS $$
    SELECT EXISTS (
        SELECT 1
        FROM calls c
        WHERE c.id = call_ref
          AND c.organization_id = org
          AND c.ended_at IS NULL
          AND NOT EXISTS (
              SELECT 1
              FROM billing_wallets
              WHERE organization_id = org
                AND max_call_seconds > 0
                AND c.created_at + max_call_seconds * INTERVAL '1 second' <= statement_timestamp()
          )
          AND EXISTS (
              SELECT 1
              FROM traffic_policies
              WHERE scope = 'global'
          )
          AND NOT EXISTS (
              SELECT 1
              FROM traffic_policies p
              WHERE (
                  p.scope IN ('global', 'org:' || org)
                  OR p.scope IN (
                      SELECT provider
                      FROM traffic_commitments
                      WHERE call_id = call_ref
                  )
              )
                AND (
                    p.suspended
                    OR c.created_at + p.max_seconds * INTERVAL '1 second' <= statement_timestamp()
                )
          )
          AND NOT EXISTS (
              SELECT 1
              FROM traffic_commitments
              WHERE call_id = call_ref
                AND LEAST(deadline, funded_until) <= statement_timestamp()
          )
    );
$$;

-- No row means denied. Zero means no configured billing deadline.
CREATE OR REPLACE FUNCTION outbound_traffic_seconds(
    call_ref UUID,
    trunk UUID,
    endpoint UUID
)
RETURNS SETOF INTEGER
LANGUAGE sql
STABLE
AS $$
    SELECT CASE
        WHEN isfinite(b.deadline) THEN
            GREATEST(1, CEIL(EXTRACT(EPOCH FROM b.deadline - statement_timestamp())))::INTEGER
        ELSE 0
    END
    FROM traffic_commitments b
    JOIN calls c
      ON c.id = b.call_id
     AND c.organization_id = b.organization_id
    WHERE c.id = call_ref
      AND c.trunk_id = trunk
      AND c.trunk_endpoint_id = endpoint
      AND b.stage = 'outbound'
      AND traffic_live(c.organization_id, c.id);
$$;

-- Called by OpenSIPS before RTPengine allocates a relay. The private adapter
-- carries the database-generated ID into OfferInbound, which checks it again.
CREATE OR REPLACE FUNCTION admit_inbound_traffic(trunk UUID, did TEXT)
RETURNS TABLE (admission_id UUID, seconds INTEGER)
LANGUAGE plpgsql
AS $$
DECLARE
    org UUID;
BEGIN
    SELECT t.organization_id
    INTO org
    FROM trunks t
    JOIN phone_numbers n
      ON n.trunk_id = t.id
     AND n.organization_id = t.organization_id
    WHERE t.id = trunk
      AND t.status = 'active'
      AND t.inbound_enabled
      AND t.direction IN ('inbound', 'bidirectional')
      AND n.number = did
      AND n.status = 'active'
      AND n.voice_enabled;

    IF NOT FOUND THEN
        RETURN;
    END IF;

    admission_id := gen_random_uuid();
    seconds := commit_traffic(
        org,
        admission_id,
        admission_id,
        'inbound',
        'inbound',
        clock_timestamp()
    );

    RETURN NEXT;
END;
$$;

-- The polling transaction locks each expiring commitment before extending it.
-- A refused extension leaves the current paid interval intact.
CREATE OR REPLACE FUNCTION renew_traffic(item traffic_commitments)
RETURNS BOOLEAN
LANGUAGE plpgsql
AS $$
DECLARE
    quote BIGINT;
    next_end TIMESTAMPTZ := item.funded_until + INTERVAL '60 seconds';
BEGIN
    SELECT second_micros * 60
    INTO quote
    FROM traffic_policies
    WHERE scope = item.provider;

    IF quote IS NULL THEN
        RETURN false;
    END IF;

    PERFORM reserve_traffic_budget(
        'org:' || item.organization_id,
        item.provider,
        quote,
        item.funded_until,
        next_end
    );

    UPDATE traffic_commitments
    SET
        funded_until = next_end,
        committed_micros = committed_micros + quote
    WHERE operation_id = item.operation_id
      AND stage = item.stage
      AND funded_until = item.funded_until;

    IF NOT FOUND THEN
        RAISE EXCEPTION 'stale traffic renewal' USING ERRCODE = 'K0001';
    END IF;

    RETURN true;
EXCEPTION
    WHEN SQLSTATE 'K0001' THEN
        RETURN false;
END;
$$;
