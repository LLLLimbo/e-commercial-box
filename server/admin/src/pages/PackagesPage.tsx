import React, { useRef, useState } from 'react';
import { PlusOutlined } from '@ant-design/icons';
import {
  ModalForm,
  PageContainer,
  ProFormDigit,
  ProFormSelect,
  ProFormText,
  ProFormTextArea,
  ProTable,
  type ActionType,
  type ProColumns,
} from '@ant-design/pro-components';
import { Alert, Button, Popconfirm, Switch, Tag } from 'antd';
import { adminApi } from '@/services/adminApi';
import type { PackageItem, PackageSavePayload, PackageStatus } from '@/types/admin';
import { formatCentsToYuan, formatDateTime } from '@/utils/format';
import { buildSolidModalProps } from '@/utils/modal';
import { notify } from '@/utils/notify';

interface PackageFormValues {
  name: string;
  priceYuan: number;
  quotaAmount: number;
  status: PackageStatus;
  sortOrder: number;
  remark: string;
}

export const PackagesPage: React.FC = () => {
  const actionRef = useRef<ActionType>();
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<PackageItem | null>(null);

  const openCreate = () => {
    setEditing(null);
    setModalOpen(true);
  };

  const openEdit = (record: PackageItem) => {
    setEditing(record);
    setModalOpen(true);
  };

  const handleQuickToggleStatus = async (record: PackageItem, checked: boolean) => {
    const payload: PackageSavePayload = {
      name: record.name,
      displayPriceCents: record.displayPriceCents,
      quotaAmount: record.quotaAmount,
      status: checked ? 'active' : 'inactive',
      sortOrder: record.sortOrder,
      remark: record.remark,
    };
    await adminApi.updatePackage(record.id, payload);
    notify.success(checked ? '套餐已上架' : '套餐已下架');
    await actionRef.current?.reload();
  };

  const handleDelete = async (id: string) => {
    await adminApi.deletePackage(id);
    notify.success('套餐已删除');
    await actionRef.current?.reload();
  };

  const columns: ProColumns<PackageItem>[] = [
    {
      title: '排序',
      dataIndex: 'sortOrder',
      width: 72,
    },
    {
      title: '套餐名称',
      dataIndex: 'name',
    },
    {
      title: '展示售价',
      dataIndex: 'displayPriceCents',
      render: (_, record) => formatCentsToYuan(record.displayPriceCents),
    },
    {
      title: '包含张数',
      dataIndex: 'quotaAmount',
      render: (_, record) => <Tag color="blue">{record.quotaAmount} 张（永久有效）</Tag>,
    },
    {
      title: '上下架状态',
      dataIndex: 'status',
      render: (_, record) => (
        <Switch
          checked={record.status === 'active'}
          checkedChildren="上架"
          unCheckedChildren="下架"
          onChange={(checked) => void handleQuickToggleStatus(record, checked)}
        />
      ),
    },
    {
      title: '备注',
      dataIndex: 'remark',
      ellipsis: true,
    },
    {
      title: '更新时间',
      dataIndex: 'updatedAt',
      render: (_, record) => formatDateTime(record.updatedAt),
    },
    {
      title: '操作',
      valueType: 'option',
      render: (_, record) => [
        <Button key="edit" type="link" size="small" onClick={() => openEdit(record)}>
          编辑
        </Button>,
        <Popconfirm
          key="delete"
          title="确认删除该套餐？已有兑换码关联时建议下架而非删除。"
          onConfirm={() => void handleDelete(record.id)}
        >
          <Button type="link" size="small" danger>
            删除
          </Button>
        </Popconfirm>,
      ],
    },
  ];

  return (
    <PageContainer title="永久有效套餐管理">
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        message="所有套餐兑换入账后均永久有效；展示售价仅用于外部淘宝店铺对应与后台财务对账，桌面客户端内不展示任何购买入口。"
      />
      <ProTable<PackageItem>
        actionRef={actionRef}
        rowKey="id"
        search={false}
        columns={columns}
        toolBarRender={() => [
          <Button key="create" type="primary" icon={<PlusOutlined />} onClick={openCreate}>
            新建套餐
          </Button>,
        ]}
        request={async () => {
          const items = await adminApi.listPackages();
          return { data: items, total: items.length, success: true };
        }}
      />

      <ModalForm<PackageFormValues>
        title={editing ? `编辑套餐 · ${editing.name}` : '新建永久有效套餐'}
        open={modalOpen}
        modalProps={buildSolidModalProps(() => setModalOpen(false))}
        initialValues={
          editing
            ? {
                name: editing.name,
                priceYuan: editing.displayPriceCents / 100,
                quotaAmount: editing.quotaAmount,
                status: editing.status,
                sortOrder: editing.sortOrder,
                remark: editing.remark,
              }
            : {
                status: 'active',
                sortOrder: 10,
                priceYuan: 10,
                quotaAmount: 30,
                remark: '',
              }
        }
        onFinish={async (values) => {
          const payload: PackageSavePayload = {
            name: values.name.trim(),
            displayPriceCents: Math.round(values.priceYuan * 100),
            quotaAmount: values.quotaAmount,
            status: values.status,
            sortOrder: values.sortOrder,
            remark: values.remark || '',
          };
          if (editing) {
            await adminApi.updatePackage(editing.id, payload);
            notify.success('套餐已更新');
          } else {
            await adminApi.createPackage(payload);
            notify.success('套餐已创建');
          }
          setModalOpen(false);
          await actionRef.current?.reload();
          return true;
        }}
      >
        <ProFormText
          name="name"
          label="套餐名称"
          placeholder="例如：30元上新热销包"
          rules={[{ required: true, message: '请输入套餐名称' }]}
        />
        <ProFormDigit
          name="priceYuan"
          label="展示售价（元）"
          min={0}
          max={99999}
          fieldProps={{ precision: 2 }}
          rules={[{ required: true, message: '请输入展示售价' }]}
        />
        <ProFormDigit
          name="quotaAmount"
          label="包含图片额度（张 · 永久有效）"
          min={1}
          max={1000000}
          fieldProps={{ precision: 0 }}
          rules={[{ required: true, message: '请输入图片额度张数' }]}
        />
        <ProFormSelect
          name="status"
          label="上架状态"
          options={[
            { label: '上架（active）', value: 'active' },
            { label: '下架（inactive）', value: 'inactive' },
          ]}
          rules={[{ required: true }]}
        />
        <ProFormDigit
          name="sortOrder"
          label="排序权重"
          min={0}
          max={9999}
          fieldProps={{ precision: 0 }}
          rules={[{ required: true }]}
        />
        <ProFormTextArea name="remark" label="内部备注" placeholder="可选运营说明" />
      </ModalForm>
    </PageContainer>
  );
};
