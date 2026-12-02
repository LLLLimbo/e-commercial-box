import React from 'react';
import { PageContainer, ProTable, type ProColumns } from '@ant-design/pro-components';
import { Tag, Typography } from 'antd';
import { useSearchParams } from 'react-router-dom';
import { adminApi } from '@/services/adminApi';
import type { LedgerChangeType, QuotaLedgerItem } from '@/types/admin';
import { formatDateTime } from '@/utils/format';

const CHANGE_TYPE_META: Record<LedgerChangeType, { text: string; color: string }> = {
  redeem: { text: '兑换入账', color: 'success' },
  reserve: { text: '生图冻结', color: 'processing' },
  deduct: { text: '落盘实扣', color: 'purple' },
  release: { text: '失败解冻', color: 'warning' },
  admin_adjust: { text: '人工调账', color: 'magenta' },
};

export const QuotaLedgerPage: React.FC = () => {
  const [searchParams] = useSearchParams();
  const initialPhone = searchParams.get('phone') || undefined;

  const columns: ProColumns<QuotaLedgerItem>[] = [
    {
      title: '时间',
      dataIndex: 'createdAt',
      search: false,
      render: (_, record) => formatDateTime(record.createdAt),
    },
    {
      title: '用户手机号',
      dataIndex: 'userPhone',
      initialValue: initialPhone,
      copyable: true,
    },
    {
      title: '流水类型',
      dataIndex: 'changeType',
      valueType: 'select',
      valueEnum: {
        redeem: { text: '兑换入账' },
        reserve: { text: '生图冻结' },
        deduct: { text: '落盘实扣' },
        release: { text: '失败解冻' },
        admin_adjust: { text: '人工调账' },
      },
      render: (_, record) => {
        const meta = CHANGE_TYPE_META[record.changeType];
        return <Tag color={meta.color}>{meta.text}</Tag>;
      },
    },
    {
      title: '可用变化',
      dataIndex: 'deltaAvailable',
      search: false,
      render: (_, record) => (
        <Typography.Text
          strong
          style={{
            color:
              record.deltaAvailable > 0
                ? '#389e0d'
                : record.deltaAvailable < 0
                  ? '#cf1322'
                  : '#8c8c8c',
          }}
        >
          {record.deltaAvailable > 0 ? `+${record.deltaAvailable}` : record.deltaAvailable}
        </Typography.Text>
      ),
    },
    {
      title: '冻结变化',
      dataIndex: 'deltaFrozen',
      search: false,
      render: (_, record) => (
        <span>{record.deltaFrozen > 0 ? `+${record.deltaFrozen}` : record.deltaFrozen}</span>
      ),
    },
    {
      title: '变动后余额（可用 / 冻结）',
      search: false,
      render: (_, record) => `${record.balanceAfter} / ${record.frozenAfter}`,
    },
    {
      title: '关联业务',
      dataIndex: 'refType',
      search: false,
      render: (_, record) =>
        record.refType ? `${record.refType}:${record.refId ?? ''}` : '-',
    },
    {
      title: '幂等键',
      dataIndex: 'idempotencyKey',
      search: false,
      ellipsis: true,
      copyable: true,
    },
    {
      title: '说明',
      dataIndex: 'description',
      search: false,
      ellipsis: true,
    },
  ];

  return (
    <PageContainer title="不可篡改额度流水审计">
      <ProTable<QuotaLedgerItem>
        rowKey="id"
        columns={columns}
        search={{ labelWidth: 'auto' }}
        request={async (params) => {
          const res = await adminApi.listQuotaLedger({
            phone: params.userPhone as string | undefined,
            changeType: params.changeType as LedgerChangeType | undefined,
            page: params.current,
            pageSize: params.pageSize,
          });
          return {
            data: res.items,
            total: res.total,
            success: true,
          };
        }}
      />
    </PageContainer>
  );
};
