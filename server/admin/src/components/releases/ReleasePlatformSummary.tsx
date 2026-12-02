import React, { useMemo } from 'react';
import { ProCard } from '@ant-design/pro-components';
import { Col, Row, Space, Tag, Typography } from 'antd';
import type { AppReleaseItem, ReleasePlatform } from '@/types/admin';
import { formatDateTime } from '@/utils/format';
import { compareSemVer } from '@/utils/semver';

export const RELEASE_PLATFORMS: Array<{ label: string; value: ReleasePlatform }> = [
  { label: 'Windows (x64)', value: 'windows-x86_64' },
  { label: 'macOS (Apple Silicon)', value: 'macos-aarch64' },
  { label: 'macOS (Intel)', value: 'macos-x86_64' },
];

export interface ReleasePlatformSummaryProps {
  releases: AppReleaseItem[];
}

export const ReleasePlatformSummary: React.FC<ReleasePlatformSummaryProps> = ({ releases }) => {
  const latestByPlatform = useMemo(() => {
    const map = new Map<ReleasePlatform, AppReleaseItem>();
    RELEASE_PLATFORMS.forEach(({ value }) => {
      const published = releases
        .filter((r) => r.platform === value && r.status === 'published')
        .sort((a, b) => compareSemVer(b.version, a.version));
      if (published[0]) {
        map.set(value, published[0]);
      }
    });
    return map;
  }, [releases]);

  return (
    <Row gutter={[16, 16]} align="stretch" style={{ marginBottom: 16 }}>
      {RELEASE_PLATFORMS.map(({ label, value }) => {
        const latest = latestByPlatform.get(value);
        return (
          <Col key={value} xs={24} md={8}>
            <ProCard
              bordered
              size="small"
              style={{ height: '100%' }}
              headStyle={{ whiteSpace: 'nowrap', gap: 8 }}
              title={
                <Typography.Text strong style={{ whiteSpace: 'nowrap' }}>
                  {label}
                </Typography.Text>
              }
              extra={
                <Tag color="blue" style={{ marginInlineEnd: 0 }}>
                  {value}
                </Tag>
              }
            >
              {latest ? (
                <Space direction="vertical" size={4} style={{ width: '100%' }}>
                  <Space wrap>
                    <Typography.Title level={4} style={{ margin: 0 }}>
                      v{latest.version}
                    </Typography.Title>
                    <Tag color={latest.isForce ? 'error' : 'success'}>
                      {latest.isForce ? '强制升级' : '可选更新'}
                    </Tag>
                  </Space>
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    最低兼容: v{latest.minRequiredVersion}
                  </Typography.Text>
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    发布时间: {formatDateTime(latest.publishedAt)}
                  </Typography.Text>
                </Space>
              ) : (
                <Space direction="vertical" size={4}>
                  <Typography.Text type="secondary">暂无已发布版本</Typography.Text>
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    可上传安装包并补全 .sig 签名后发布
                  </Typography.Text>
                </Space>
              )}
            </ProCard>
          </Col>
        );
      })}
    </Row>
  );
};
