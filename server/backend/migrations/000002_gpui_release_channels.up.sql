ALTER TABLE app_releases
    DROP CONSTRAINT app_releases_platform_check,
    ADD CONSTRAINT app_releases_platform_check CHECK (platform IN (
        'windows-x86_64', 'macos-aarch64', 'macos-x86_64',
        'gpui-windows-x86_64', 'gpui-macos-aarch64', 'gpui-macos-x86_64'
    ));
