import React from 'react';
import { PageContainer, ProTable, type ProColumns } from '@ant-design/pro-components';
import { Tag } from 'antd';
import { adminApi } from '@/services/adminApi';
import type { AuditLogItem } from '@/types/admin';
import { formatDateTime } from '@/utils/format';

export const AuditLogsPage: React.FC = () => {
  const columns: ProColumns<AuditLogItem>[] = [
    {
      title: '操作时间',
      dataIndex: 'createdAt',
      search: false,
      render: (_, record) => formatDateTime(record.createdAt),
    },
    {
      title: '管理员',
      dataIndex: 'adminUsername',
    },
    {
      title: '动作类型',
      dataIndex: 'action',
      render: (_, record) => <Tag color="blue">{record.action}</Tag>,
    },
    {
      title: '目标类型',
      dataIndex: 'targetType',
      valueType: 'select',
      valueEnum: {
        user: { text: '用户 (user)' },
        package: { text: '套餐 (package)' },
        redemption_batch: { text: '兑换码批次 (redemption_batch)' },
        redemption_code: { text: '兑换码 (redemption_code)' },
        generation_run: { text: '生图任务 (generation_run)' },
        ai_provider: { text: 'AI 供应商 (ai_provider)' },
        prompt_template: { text: '系统提示词 (prompt_template)' },
        announcement: { text: '公告 (announcement)' },
        app_release: { text: '版本发布 (app_release)' },
        support_group: { text: '售后微信群 (support_group)' },
      },
    },
    {
      title: '目标 ID',
      dataIndex: 'targetId',
      search: false,
      copyable: true,
    },
    {
      title: '操作明细（JSON）',
      dataIndex: 'detail',
      search: false,
      render: (_, record) => (
        <code style={{ fontSize: 12 }}>{JSON.stringify(record.detail)}</code>
      ),
    },
  ];

  return (
    <PageContainer title="管理员操作审计日志">
      <ProTable<AuditLogItem>
        rowKey="id"
        columns={columns}
        search={{ labelWidth: 'auto' }}
        request={async (params) => {
          const res = await adminApi.listAuditLogs({
            adminUsername: params.adminUsername as string | undefined,
            action: params.action as string | undefined,
            targetType: params.targetType as string | undefined,
            page: params.current,
            pageSize: params.pageSize,
          });
          return { data: res.items, total: res.total, success: true };
        }}
      />
    </PageContainer>
  );
};
