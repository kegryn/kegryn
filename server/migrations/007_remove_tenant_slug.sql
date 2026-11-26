-- 007_remove_tenant_slug.sql
ALTER TABLE tenants
    DROP CONSTRAINT IF EXISTS uq_tenants_slug,
    DROP COLUMN IF EXISTS slug;
