-- Operator controls are independent of customer balances. A NULL ceiling is
-- unlimited. A zero ceiling blocks new commitments. Rates are USD micros.
CREATE TABLE traffic_policies (
    scope TEXT PRIMARY KEY CHECK (scope = 'global' OR scope LIKE 'org:%' OR scope LIKE 'provider:%'),
    suspended BOOLEAN NOT NULL DEFAULT false,
    max_seconds INTEGER CHECK (max_seconds BETWEEN 1 AND 86400),
    daily_micros BIGINT CHECK (daily_micros >= 0),
    monthly_micros BIGINT CHECK (monthly_micros >= 0),
    setup_micros BIGINT CHECK (setup_micros >= 0),
    second_micros BIGINT CHECK (second_micros >= 0)
);

INSERT INTO traffic_policies (scope) VALUES ('global');

CREATE TABLE traffic_totals (
    scope TEXT NOT NULL,
    period TEXT NOT NULL CHECK (period IN ('day','month')),
    starts_on DATE NOT NULL,
    committed_micros BIGINT NOT NULL CHECK (committed_micros >= 0),
    PRIMARY KEY (scope, period, starts_on)
);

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
        LEFT JOIN traffic_policies p ON p.scope = k.scope ORDER BY k.ord
    LOOP
        FOREACH window_name IN ARRAY ARRAY['day','month'] LOOP
            window_limit := CASE window_name WHEN 'day' THEN policy.daily_micros ELSE policy.monthly_micros END;
            IF window_limit = 0 OR quote > window_limit THEN
                RAISE EXCEPTION 'infrastructure budget exhausted' USING ERRCODE = 'K0001';
            END IF;
            CONTINUE WHEN quote = 0;
            FOR window_start IN
                SELECT DISTINCT date_trunc(window_name, instant AT TIME ZONE 'UTC')::date
                FROM unnest(ARRAY[
                    observed,
                    CASE WHEN isfinite(until_at) THEN until_at - interval '1 microsecond' ELSE observed END
                ]) AS instant
                ORDER BY 1
            LOOP
                INSERT INTO traffic_totals AS t VALUES (policy.scope, window_name, window_start, quote)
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
