import React, { useEffect, useState } from 'react';
import {
  CheckCircleOutlined,
  ClockCircleOutlined,
  CloudServerOutlined,
  PictureOutlined,
  ReloadOutlined,
  TagOutlined,
  UserAddOutlined,
} from '@ant-design/icons';
import { PageContainer, ProCard, StatisticCard } from '@ant-design/pro-components';
import { Button, Col, Row, Space, Spin, Tag, Typography } from 'antd';
import { useNavigate } from 'react-router-dom';
import { TrendChart } from '@/components/TrendChart';
import { adminApi } from '@/services/adminApi';
import type { CircuitState, DashboardStats } from '@/types/admin';
import { formatBytes } from '@/utils/format';

const CIRCUIT_COLOR: Record<CircuitState, string> = {
  CLOSED: 'success',
  HALF_OPEN: 'warning',
  OPEN: 'error',
};

export const DashboardPage: React.FC = () => {
  const navigate = useNavigate();
  const [loading, setLoading] = useState(true);
  const [stats, setStats] = useState<DashboardStats | null>(null);

  const loadStats = async () => {
    setLoading(true);
    try {
      const data = await adminApi.getDashboardStats();
      setStats(data);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void loadStats();
  }, []);

  return (
    <PageContainer
      title="运营概览看板"
      extra={[
        <Button key="refresh" icon={<ReloadOutlined />} onClick={() => void loadStats()}>
          刷新数据
        </Button>,
      ]}
    >
      <Spin spinning={loading}>
        <Row gutter={[16, 16]} align="stretch">
          <Col xs={24} sm={12} lg={6}>
            <StatisticCard
              style={{ height: '100%' }}
              statistic={{
                title: '今日新注册用户',
                value: stats?.todayNewUsers ?? 0,
                suffix: '人',
                icon: <UserAddOutlined style={{ fontSize: 28, color: '#1677ff' }} />,
              }}
            />
          </Col>
          <Col xs={24} sm={12} lg={6}>
            <StatisticCard
              style={{ height: '100%' }}
              statistic={{
                title: '今日核销张数',
                value: stats?.todayRedeemedQuota ?? 0,
                suffix: '张',
                icon: <TagOutlined style={{ fontSize: 28, color: '#52c41a' }} />,
              }}
            />
          </Col>
          <Col xs={24} sm={12} lg={6}>
            <StatisticCard
              style={{ height: '100%' }}
              statistic={{
                title: '今日成功生图数',
                value: stats?.todaySuccessImages ?? 0,
                suffix: '张',
                description: `失败 ${stats?.todayFailedImages ?? 0} 张`,
                icon: <PictureOutlined style={{ fontSize: 28, color: '#722ed1' }} />,
              }}
            />
          </Col>
          <Col xs={24} sm={12} lg={6}>
            <StatisticCard
              style={{ height: '100%' }}
              statistic={{
                title: '活跃生图任务数',
                value: stats?.activeRuns ?? 0,
                suffix: '个',
                icon: <ClockCircleOutlined style={{ fontSize: 28, color: '#fa8c16' }} />,
              }}
            />
          </Col>
        </Row>

        <ProCard
          title="上游供应商健康状态条"
          style={{ marginTop: 16 }}
          extra={
            <Button type="link" onClick={() => navigate('/providers')}>
              进入路由池管理
            </Button>
          }
        >
          <Space wrap size={[12, 12]}>
            {(stats?.providerHealth ?? []).map((p) => (
              <ProCard
                key={p.id}
                bordered
                size="small"
                style={{ minWidth: 240 }}
              >
                <Space direction="vertical" size={4} style={{ width: '100%' }}>
                  <Space style={{ justifyContent: 'space-between', width: '100%' }}>
                    <Typography.Text strong>{p.name}</Typography.Text>
                    <Tag color={CIRCUIT_COLOR[p.circuitState]}>{p.circuitState}</Tag>
                  </Space>
                  <Space size="small">
                    <Tag>{p.poolType === 'llm_vision' ? 'LLM 池' : '生图池'}</Tag>
                    <Tag color={p.enabled ? 'blue' : 'default'}>
                      {p.enabled ? '启用中' : '已停用'}
                    </Tag>
                  </Space>
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    成功率 {p.successRate.toFixed(1)}% · P95 {p.p95LatencyMs} ms
                  </Typography.Text>
                </Space>
              </ProCard>
            ))}
          </Space>
        </ProCard>

        <Row gutter={[16, 16]} align="stretch" style={{ marginTop: 16 }}>
          <Col xs={24} lg={17}>
            <ProCard title="近 7 日核心指标趋势" style={{ height: '100%' }}>
              <TrendChart data={stats?.trend7d ?? []} />
            </ProCard>
          </Col>
          <Col xs={24} lg={7}>
            <ProCard
              title="OSS / S3 存储概览"
              style={{ height: '100%' }}
              extra={<CloudServerOutlined style={{ color: '#1677ff' }} />}
            >
              <Space direction="vertical" size="middle" style={{ width: '100%' }}>
                <div>
                  <Typography.Text type="secondary">7 天临时目录（ephemeral/）</Typography.Text>
                  <div style={{ fontSize: 20, fontWeight: 600, marginTop: 4 }}>
                    {stats?.ossEphemeralCount ?? 0} 个对象
                  </div>
                  <Typography.Text type="secondary">
                    占用容量: {formatBytes(stats?.ossEphemeralBytes ?? 0)}
                  </Typography.Text>
                </div>
                <div>
                  <Typography.Text type="secondary">长期静态目录（assets/）</Typography.Text>
                  <div style={{ fontSize: 20, fontWeight: 600, marginTop: 4 }}>
                    {stats?.ossLongTermCount ?? 0} 个资源
                  </div>
                  <Space size={4}>
                    <CheckCircleOutlined style={{ color: '#52c41a' }} />
                    <Typography.Text type="secondary">安装包与售后群二维码不受 7 天清理影响</Typography.Text>
                  </Space>
                </div>
              </Space>
            </ProCard>
          </Col>
        </Row>
      </Spin>
    </PageContainer>
  );
};
