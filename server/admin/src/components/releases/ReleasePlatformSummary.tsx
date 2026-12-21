import React, { useMemo } from 'react';
import { ProCard } from '@ant-design/pro-components';
import { Col, Divider, Row, Space, Tag, Typography } from 'antd';
import type { AppReleaseItem, ReleasePlatform } from '@/types/admin';
import { formatDateTime } from '@/utils/format';
import { compareSemVer } from '@/utils/semver';

const TARGETS = [
  { label: 'Windows (x64)', value: 'windows-x86_64' },
  { label: 'macOS (Apple Silicon)', value: 'macos-aarch64' },
  { label: 'macOS (Intel)', value: 'macos-x86_64' },
] as const;

export const RELEASE_PLATFORMS: Array<{ label: string; value: ReleasePlatform }> =
  TARGETS.flatMap(({ label, value }) => [
    { label: `GPUI · ${label}`, value: `gpui-${value}` as const },
    { label: `Tauri · ${label}`, value },
  ]);

export interface ReleasePlatformSummaryProps {
  releases: AppReleaseItem[];
}

export const ReleasePlatformSummary: React.FC<ReleasePlatformSummaryProps> = ({ releases }) => {
  const latest = useMemo(() => {
    const map = new Map<ReleasePlatform, AppReleaseItem>();
    for (const release of releases) {
      if (release.status !== 'published') continue;
      const current = map.get(release.platform);
      if (!current || compareSemVer(release.version, current.version) > 0) {
        map.set(release.platform, release);
      }
    }
    return map;
  }, [releases]);

  function channel(platform: ReleasePlatform) {
    const item = latest.get(platform);
    const native = platform.startsWith('gpui-');
    return (
      <Space direction="vertical" size={4} style={{ width: '100%' }}>
        <Space wrap size={6}>
          <Tag color={native ? 'blue' : 'default'} style={{ margin: 0 }}>{platform}</Tag>
          {item && <Typography.Text strong>v{item.version}</Typography.Text>}
          {item && <Tag color={item.isForce ? 'error' : 'success'}>
            {item.isForce ? '强制升级' : '可选更新'}
          </Tag>}
        </Space>
        <Typography.Text type="secondary" style={{ fontSize: 12 }}>
          {item
            ? `最低兼容 v${item.minRequiredVersion} · ${formatDateTime(item.publishedAt)}`
            : native ? '尚未发布 GPUI 版本' : '暂无已发布版本'}
        </Typography.Text>
      </Space>
    );
  }

  return (
    <Row gutter={[16, 16]} align="stretch" style={{ marginBottom: 16 }}>
      {TARGETS.map(({ label, value }) => (
        <Col key={value} xs={24} lg={8}>
          <ProCard bordered size="small" title={label} style={{ height: '100%' }}>
            {channel(`gpui-${value}`)}
            <Divider style={{ margin: '12px 0' }} />
            {channel(value)}
          </ProCard>
        </Col>
      ))}
    </Row>
  );
};
