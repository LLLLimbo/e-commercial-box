-- The constraint intentionally prevents rollback while native release records still exist.
ALTER TABLE app_releases
    DROP CONSTRAINT app_releases_platform_check,
    ADD CONSTRAINT app_releases_platform_check CHECK (platform IN (
        'windows-x86_64', 'macos-aarch64', 'macos-x86_64'
    ));
