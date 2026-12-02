import React, { useRef, useState } from 'react';
import {
  PageContainer,
  ProTable,
  type ActionType,
  type ProColumns,
} from '@ant-design/pro-components';
import { Button, Descriptions, Drawer, Popconfirm, Tag, Typography } from 'antd';
import { adminApi } from '@/services/adminApi';
import type { GenerationRunItem, RunStatus, RunType } from '@/types/admin';
import { formatDateTime } from '@/utils/format';
import { notify } from '@/utils/notify';

const RUN_STATUS_COLOR: Record<RunStatus, string> = {
  PENDING: 'default',
  RUNNING: 'processing',
  WAITING_INPUT: 'warning',
  WAITING_PROMPTS: 'cyan',
  COMPLETED: 'success',
  PARTIAL: 'gold',
  FAILED: 'error',
  INTERRUPTED: 'volcano',
  CANCELED: 'default',
};

export const RunsPage: React.FC = () => {
  const actionRef = useRef<ActionType>();
  const [detailRun, setDetailRun] = useState<GenerationRunItem | null>(null);

  const handleReconcile = async (record: GenerationRunItem) => {
    const updated = await adminApi.reconcileRun(record.id);
    notify.success('已执行异常冻结对账与释放');
    setDetailRun(updated);
    await actionRef.current?.reload();
  };

  const columns: ProColumns<GenerationRunItem>[] = [
    {
      title: '任务 ID',
      dataIndex: 'id',
      search: false,
      copyable: true,
      ellipsis: true,
      width: 140,
    },
    {
      title: '用户手机号',
      dataIndex: 'userPhone',
    },
    {
      title: '作品名称',
      dataIndex: 'projectName',
      search: false,
      ellipsis: true,
    },
    {
      title: '任务类型',
      dataIndex: 'runType',
      valueType: 'select',
      valueEnum: {
        create: { text: '整套生图' },
        recompose: { text: '主图换构图' },
        repaint: { text: '局部修改' },
        replay: { text: '原方案重绘' },
      },
    },
    {
      title: '当前状态',
      dataIndex: 'status',
      valueType: 'select',
      valueEnum: {
        PENDING: { text: 'PENDING' },
        RUNNING: { text: 'RUNNING' },
        WAITING_INPUT: { text: 'WAITING_INPUT' },
        WAITING_PROMPTS: { text: 'WAITING_PROMPTS' },
        COMPLETED: { text: 'COMPLETED' },
        PARTIAL: { text: 'PARTIAL' },
        FAILED: { text: 'FAILED' },
        INTERRUPTED: { text: 'INTERRUPTED' },
        CANCELED: { text: 'CANCELED' },
      },
      render: (_, record) => (
        <Tag color={RUN_STATUS_COLOR[record.status]}>{record.status}</Tag>
      ),
    },
    {
      title: '失败/当前阶段',
      dataIndex: 'stage',
      search: false,
      render: (_, record) => <Tag color="geekblue">{record.stage}</Tag>,
    },
    {
      title: '冻结 / 实扣（张）',
      search: false,
      render: (_, record) => `${record.reservedQuota} / ${record.deductedQuota}`,
    },
    {
      title: '错误摘要',
      dataIndex: 'errorCode',
      search: false,
      ellipsis: true,
      render: (_, record) =>
        record.errorCode ? (
          <Typography.Text type="danger">
            {record.errorCode}: {record.errorMessage || ''}
          </Typography.Text>
        ) : (
          '-'
        ),
    },
    {
      title: '创建时间',
      dataIndex: 'createdAt',
      search: false,
      render: (_, record) => formatDateTime(record.createdAt),
    },
    {
      title: '操作',
      valueType: 'option',
      render: (_, record) => [
        <Button key="detail" type="link" size="small" onClick={() => setDetailRun(record)}>
          排障详情
        </Button>,
        <Popconfirm
          key="reconcile"
          title="确认触发异常冻结对账（reconcile）并释放未落盘冻结额度？"
          onConfirm={() => void handleReconcile(record)}
        >
          <Button type="link" size="small" danger>
            触发 Reconcile
          </Button>
        </Popconfirm>,
      ],
    },
  ];

  return (
    <PageContainer title="生图任务与排障监控">
      <ProTable<GenerationRunItem>
        actionRef={actionRef}
        rowKey="id"
        columns={columns}
        search={{ labelWidth: 'auto' }}
        request={async (params) => {
          const res = await adminApi.listRuns({
            phone: params.userPhone as string | undefined,
            status: params.status as RunStatus | undefined,
            runType: params.runType as RunType | undefined,
            page: params.current,
            pageSize: params.pageSize,
          });
          return { data: res.items, total: res.total, success: true };
        }}
      />

      <Drawer
        title={`任务排障详情 · ${detailRun?.id ?? ''}`}
        width={560}
        open={Boolean(detailRun)}
        onClose={() => setDetailRun(null)}
        extra={
          detailRun ? (
            <Popconfirm
              title="确认触发异常冻结对账并释放未落盘额度？"
              onConfirm={() => void handleReconcile(detailRun)}
            >
              <Button type="primary" danger>
                人工触发 Reconcile
              </Button>
            </Popconfirm>
          ) : null
        }
      >
        {detailRun ? (
          <Descriptions bordered column={1} size="small">
            <Descriptions.Item label="任务 ID">{detailRun.id}</Descriptions.Item>
            <Descriptions.Item label="用户手机号">{detailRun.userPhone || detailRun.userId}</Descriptions.Item>
            <Descriptions.Item label="作品名称">{detailRun.projectName || detailRun.projectId}</Descriptions.Item>
            <Descriptions.Item label="任务类型">{detailRun.runType}</Descriptions.Item>
            <Descriptions.Item label="状态">
              <Tag color={RUN_STATUS_COLOR[detailRun.status]}>{detailRun.status}</Tag>
            </Descriptions.Item>
            <Descriptions.Item label="执行 / 失败阶段">
              <Tag color="geekblue">{detailRun.stage}</Tag>
            </Descriptions.Item>
            <Descriptions.Item label="冻结 / 实扣额度">
              预占 {detailRun.reservedQuota} 张 / 已扣 {detailRun.deductedQuota} 张
            </Descriptions.Item>
            <Descriptions.Item label="Rule 版本">V{detailRun.ruleVersion}</Descriptions.Item>
            <Descriptions.Item label="错误码">{detailRun.errorCode || '-'}</Descriptions.Item>
            <Descriptions.Item label="脱敏错误摘要">{detailRun.errorMessage || '-'}</Descriptions.Item>
            <Descriptions.Item label="创建时间">{formatDateTime(detailRun.createdAt)}</Descriptions.Item>
            <Descriptions.Item label="更新时间">{formatDateTime(detailRun.updatedAt)}</Descriptions.Item>
          </Descriptions>
        ) : null}
      </Drawer>
    </PageContainer>
  );
};
