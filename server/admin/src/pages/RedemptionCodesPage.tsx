import React, { useEffect, useRef, useState } from 'react';
import { DownloadOutlined, PlusOutlined } from '@ant-design/icons';
import {
  ModalForm,
  PageContainer,
  ProFormDateTimePicker,
  ProFormDigit,
  ProFormSelect,
  ProFormText,
  ProTable,
  type ActionType,
  type ProColumns,
} from '@ant-design/pro-components';
import { Alert, Button, Popconfirm, Tabs, Tag } from 'antd';
import { adminApi } from '@/services/adminApi';
import type {
  PackageItem,
  RedemptionBatch,
  RedemptionCodeItem,
  RedemptionCodeStatus,
} from '@/types/admin';
import { formatDateTime, triggerBlobDownload } from '@/utils/format';
import { buildSolidModalProps } from '@/utils/modal';
import { notify } from '@/utils/notify';

export const RedemptionCodesPage: React.FC = () => {
  const batchActionRef = useRef<ActionType>();
  const codeActionRef = useRef<ActionType>();
  const [activeTab, setActiveTab] = useState<'batches' | 'codes'>('batches');
  const [selectedBatchId, setSelectedBatchId] = useState<string | undefined>(undefined);
  const [createOpen, setCreateOpen] = useState(false);
  const [packages, setPackages] = useState<PackageItem[]>([]);

  useEffect(() => {
    void adminApi.listPackages().then(setPackages).catch(() => {});
  }, []);

  const handleExportCsv = async (batch: RedemptionBatch) => {
    const { blob, filename } = await adminApi.exportRedemptionBatchCsv(batch.id);
    triggerBlobDownload(blob, filename);
    notify.success(`已导出发卡文件 ${filename}`);
  };

  const handleVoidBatch = async (id: string) => {
    await adminApi.voidRedemptionBatch(id);
    notify.success('整批兑换码已作废');
    await batchActionRef.current?.reload();
    await codeActionRef.current?.reload();
  };

  const handleVoidCode = async (id: string) => {
    await adminApi.voidRedemptionCode(id);
    notify.success('该兑换码已作废');
    await codeActionRef.current?.reload();
  };

  const batchColumns: ProColumns<RedemptionBatch>[] = [
    { title: '批次名称', dataIndex: 'batchName' },
    { title: '关联套餐', dataIndex: 'packageName' },
    {
      title: '发卡渠道标签',
      dataIndex: 'channelTag',
      render: (_, record) => <Tag>{record.channelTag}</Tag>,
    },
    {
      title: '核销进度',
      render: (_, record) => `${record.redeemedCount} / ${record.totalCount}`,
    },
    {
      title: '兑换码有效期截止',
      dataIndex: 'codeExpiresAt',
      render: (_, record) => (record.codeExpiresAt ? formatDateTime(record.codeExpiresAt) : '不限期'),
    },
    {
      title: '批次状态',
      dataIndex: 'status',
      render: (_, record) => (
        <Tag color={record.status === 'active' ? 'success' : 'error'}>
          {record.status === 'active' ? '生效中' : '已整批作废'}
        </Tag>
      ),
    },
    {
      title: '创建时间',
      dataIndex: 'createdAt',
      render: (_, record) => formatDateTime(record.createdAt),
    },
    {
      title: '操作',
      valueType: 'option',
      render: (_, record) => [
        <Button
          key="codes"
          type="link"
          size="small"
          onClick={() => {
            setSelectedBatchId(record.id);
            setActiveTab('codes');
            void codeActionRef.current?.reload();
          }}
        >
          明细追溯
        </Button>,
        <Button
          key="export"
          type="link"
          size="small"
          icon={<DownloadOutlined />}
          onClick={() => void handleExportCsv(record)}
        >
          导出CSV
        </Button>,
        record.status === 'active' ? (
          <Popconfirm
            key="void"
            title="确认整批作废所有未核销兑换码？"
            onConfirm={() => void handleVoidBatch(record.id)}
          >
            <Button type="link" size="small" danger>
              整批作废
            </Button>
          </Popconfirm>
        ) : null,
      ],
    },
  ];

  const codeColumns: ProColumns<RedemptionCodeItem>[] = [
    {
      title: '掩码（不可见明文）',
      dataIndex: 'codeMask',
      copyable: true,
    },
    {
      title: '所属批次',
      dataIndex: 'batchName',
      search: false,
    },
    {
      title: '所属套餐',
      dataIndex: 'packageName',
      search: false,
    },
    {
      title: '状态',
      dataIndex: 'status',
      valueType: 'select',
      valueEnum: {
        unused: { text: '未使用', status: 'Default' },
        redeemed: { text: '已核销', status: 'Success' },
        voided: { text: '已作废', status: 'Error' },
      },
      render: (_, record) => {
        const colorMap: Record<RedemptionCodeStatus, string> = {
          unused: 'blue',
          redeemed: 'success',
          voided: 'error',
        };
        const textMap: Record<RedemptionCodeStatus, string> = {
          unused: '未使用',
          redeemed: '已核销',
          voided: '已作废',
        };
        return <Tag color={colorMap[record.status]}>{textMap[record.status]}</Tag>;
      },
    },
    {
      title: '核销手机号',
      dataIndex: 'redeemedByPhone',
      render: (_, record) => record.redeemedByPhone || '-',
    },
    {
      title: '核销时间',
      dataIndex: 'redeemedAt',
      search: false,
      render: (_, record) => formatDateTime(record.redeemedAt),
    },
    {
      title: '核销设备',
      dataIndex: 'redeemedDevice',
      search: false,
      render: (_, record) => record.redeemedDevice || '-',
    },
    {
      title: '操作',
      valueType: 'option',
      render: (_, record) =>
        record.status === 'unused'
          ? [
              <Popconfirm
                key="void"
                title="确认作废该单码？"
                onConfirm={() => void handleVoidCode(record.id)}
              >
                <Button type="link" size="small" danger>
                  作废单码
                </Button>
              </Popconfirm>,
            ]
          : [],
    },
  ];

  return (
    <PageContainer title="兑换码与发卡管理">
      <Alert
        type="warning"
        showIcon
        style={{ marginBottom: 16 }}
        message="安全规范：服务端数据库仅存加盐哈希与掩码，单码列表仅脱敏掩码展示；生成批次后请及时导出一次性 CSV 发卡文件供淘宝发卡使用。"
      />
      <Tabs
        activeKey={activeTab}
        onChange={(key) => {
          setActiveTab(key as 'batches' | 'codes');
          if (key === 'batches') {
            setSelectedBatchId(undefined);
          }
        }}
        items={[
          {
            key: 'batches',
            label: '批次管理',
            children: (
              <ProTable<RedemptionBatch>
                actionRef={batchActionRef}
                rowKey="id"
                search={false}
                columns={batchColumns}
                toolBarRender={() => [
                  <Button
                    key="generate"
                    type="primary"
                    icon={<PlusOutlined />}
                    onClick={() => setCreateOpen(true)}
                  >
                    批量生成兑换码
                  </Button>,
                ]}
                request={async (params) => {
                  const res = await adminApi.listRedemptionBatches({
                    page: params.current,
                    pageSize: params.pageSize,
                  });
                  return { data: res.items, total: res.total, success: true };
                }}
              />
            ),
          },
          {
            key: 'codes',
            label: selectedBatchId ? '单码明细（已按批次筛选）' : '单码明细',
            children: (
              <ProTable<RedemptionCodeItem>
                actionRef={codeActionRef}
                rowKey="id"
                columns={codeColumns}
                search={{ labelWidth: 'auto' }}
                params={{ batchId: selectedBatchId }}
                toolBarRender={() =>
                  selectedBatchId
                    ? [
                        <Button
                          key="clear-filter"
                          onClick={() => setSelectedBatchId(undefined)}
                        >
                          查看全部批次单码
                        </Button>,
                      ]
                    : []
                }
                request={async (params) => {
                  const res = await adminApi.listRedemptionCodes({
                    batchId: params.batchId as string | undefined,
                    codeMask: params.codeMask as string | undefined,
                    status: params.status as RedemptionCodeStatus | undefined,
                    redeemedPhone: params.redeemedByPhone as string | undefined,
                    page: params.current,
                    pageSize: params.pageSize,
                  });
                  return { data: res.items, total: res.total, success: true };
                }}
              />
            ),
          },
        ]}
      />

      <ModalForm<{
        packageId: string;
        batchName: string;
        channelTag: string;
        count: number;
        codeExpiresAt?: string;
      }>
        title="批量生成兑换码（1–5000 个）"
        open={createOpen}
        modalProps={buildSolidModalProps(() => setCreateOpen(false))}
        initialValues={{
          channelTag: 'taobao',
          count: 50,
          packageId: packages[0]?.id,
        }}
        onFinish={async (values) => {
          const created = await adminApi.createRedemptionBatch({
            packageId: values.packageId,
            batchName: values.batchName.trim(),
            channelTag: values.channelTag.trim(),
            count: values.count,
            codeExpiresAt: values.codeExpiresAt || null,
          });
          notify.success(`已生成批次【${created.batchName}】，可点击“导出CSV”下载发卡文件`);
          setCreateOpen(false);
          await batchActionRef.current?.reload();
          await codeActionRef.current?.reload();
          return true;
        }}
      >
        <ProFormSelect
          name="packageId"
          label="绑定永久套餐"
          options={packages.map((p) => ({
            label: `${p.name}（${p.quotaAmount} 张）`,
            value: p.id,
          }))}
          rules={[{ required: true, message: '请选择套餐' }]}
        />
        <ProFormText
          name="batchName"
          label="批次名称"
          placeholder="例如：淘宝10月第一批"
          rules={[{ required: true, message: '请输入批次名称' }]}
        />
        <ProFormText
          name="channelTag"
          label="发卡渠道标签"
          rules={[{ required: true, message: '请输入渠道标签' }]}
        />
        <ProFormDigit
          name="count"
          label="生成数量（1–5000）"
          min={1}
          max={5000}
          fieldProps={{ precision: 0 }}
          rules={[{ required: true, message: '请输入 1 至 5000 之间的数量' }]}
        />
        <ProFormDateTimePicker
          name="codeExpiresAt"
          label="未核销兑换码截止时间（可选）"
          placeholder="留空表示永不过期"
        />
      </ModalForm>
    </PageContainer>
  );
};
