import React, { useRef, useState } from 'react';
import {
  ModalForm,
  PageContainer,
  ProFormDigit,
  ProFormRadio,
  ProFormTextArea,
  ProTable,
  type ActionType,
  type ProColumns,
} from '@ant-design/pro-components';
import { Button, Popconfirm, Space, Tag, Typography } from 'antd';
import { useNavigate } from 'react-router-dom';
import { adminApi } from '@/services/adminApi';
import type { AppUser, UserStatus } from '@/types/admin';
import { formatDateTime } from '@/utils/format';
import { buildSolidModalProps } from '@/utils/modal';
import { notify } from '@/utils/notify';

export const UsersPage: React.FC = () => {
  const actionRef = useRef<ActionType>();
  const navigate = useNavigate();
  const [adjustUser, setAdjustUser] = useState<AppUser | null>(null);

  const handleToggleStatus = async (record: AppUser) => {
    const nextStatus: UserStatus = record.status === 'active' ? 'disabled' : 'active';
    await adminApi.updateUserStatus(record.id, nextStatus);
    notify.success(nextStatus === 'active' ? '账号已启用' : '账号已停用');
    await actionRef.current?.reload();
  };

  const columns: ProColumns<AppUser>[] = [
    {
      title: '手机号',
      dataIndex: 'phone',
      copyable: true,
    },
    {
      title: '状态',
      dataIndex: 'status',
      valueType: 'select',
      valueEnum: {
        active: { text: '正常', status: 'Success' },
        disabled: { text: '已停用', status: 'Error' },
      },
      render: (_, record) => (
        <Tag color={record.status === 'active' ? 'success' : 'error'}>
          {record.status === 'active' ? '正常' : '已停用'}
        </Tag>
      ),
    },
    {
      title: '可用额度（张）',
      dataIndex: 'availableQuota',
      search: false,
      render: (_, record) => (
        <Typography.Text strong style={{ color: record.availableQuota > 0 ? '#389e0d' : '#8c8c8c' }}>
          {record.availableQuota}
        </Typography.Text>
      ),
    },
    {
      title: '冻结中额度（张）',
      dataIndex: 'frozenQuota',
      search: false,
      render: (_, record) => (
        <Tag color={record.frozenQuota > 0 ? 'warning' : 'default'}>{record.frozenQuota}</Tag>
      ),
    },
    {
      title: '累计生图（张）',
      dataIndex: 'totalGenerated',
      search: false,
    },
    {
      title: '注册时间',
      dataIndex: 'createdAt',
      search: false,
      render: (_, record) => formatDateTime(record.createdAt),
    },
    {
      title: '操作',
      valueType: 'option',
      render: (_, record) => [
        <Button key="adjust" type="link" size="small" onClick={() => setAdjustUser(record)}>
          人工调账
        </Button>,
        <Button
          key="ledger"
          type="link"
          size="small"
          onClick={() => navigate(`/quota-ledger?phone=${encodeURIComponent(record.phone)}`)}
        >
          查看流水
        </Button>,
        <Popconfirm
          key="status"
          title={record.status === 'active' ? '确认停用该账号？' : '确认恢复启用该账号？'}
          onConfirm={() => void handleToggleStatus(record)}
        >
          <Button type="link" size="small" danger={record.status === 'active'}>
            {record.status === 'active' ? '停用' : '启用'}
          </Button>
        </Popconfirm>,
      ],
    },
  ];

  return (
    <PageContainer title="用户管理">
      <ProTable<AppUser>
        actionRef={actionRef}
        rowKey="id"
        columns={columns}
        search={{ labelWidth: 'auto' }}
        request={async (params) => {
          const res = await adminApi.listUsers({
            phone: params.phone as string | undefined,
            status: params.status as UserStatus | undefined,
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

      <ModalForm<{ direction: 'add' | 'deduct'; amount: number; reason: string }>
        title={`人工调账 · ${adjustUser?.phone ?? ''}`}
        open={Boolean(adjustUser)}
        modalProps={buildSolidModalProps(() => setAdjustUser(null))}
        initialValues={{ direction: 'add', amount: 10 }}
        onFinish={async (values) => {
          if (!adjustUser) return false;
          const delta = values.direction === 'add' ? values.amount : -values.amount;
          await adminApi.adjustUserQuota(adjustUser.id, {
            deltaAvailable: delta,
            reason: values.reason.trim(),
          });
          notify.success('调账成功，已写入额度流水与审计日志');
          setAdjustUser(null);
          await actionRef.current?.reload();
          return true;
        }}
      >
        {adjustUser ? (
          <Space style={{ marginBottom: 16 }}>
            <Tag color="green">当前可用: {adjustUser.availableQuota} 张</Tag>
            <Tag color="orange">当前冻结: {adjustUser.frozenQuota} 张</Tag>
          </Space>
        ) : null}
        <ProFormRadio.Group
          name="direction"
          label="调账方向"
          options={[
            { label: '赠送 / 补发（增加额度）', value: 'add' },
            { label: '异常扣减（减少额度）', value: 'deduct' },
          ]}
          rules={[{ required: true }]}
        />
        <ProFormDigit
          name="amount"
          label="调整张数"
          min={1}
          max={100000}
          fieldProps={{ precision: 0 }}
          rules={[{ required: true, message: '请输入正整数张数' }]}
        />
        <ProFormTextArea
          name="reason"
          label="调账原因（必填，记入审计日志）"
          placeholder="例如：淘宝订单 #12345 异常补偿 10 张"
          rules={[
            { required: true, message: '请填写调账原因' },
            {
              validator: (_: unknown, value: string) =>
                value && value.trim().length > 0
                  ? Promise.resolve()
                  : Promise.reject(new Error('调账原因不能为空白')),
            },
          ]}
        />
      </ModalForm>
    </PageContainer>
  );
};
