import React, { useRef, useState } from 'react';
import { PlusOutlined } from '@ant-design/icons';
import {
  ModalForm,
  PageContainer,
  ProFormSelect,
  ProFormSwitch,
  ProFormText,
  ProFormTextArea,
  ProTable,
  type ActionType,
  type ProColumns,
} from '@ant-design/pro-components';
import { Button, Popconfirm, Segmented, Tag } from 'antd';
import { adminApi } from '@/services/adminApi';
import type {
  AppReleaseItem,
  AppReleaseSavePayload,
  ReleasePlatform,
} from '@/types/admin';
import { formatDateTime } from '@/utils/format';
import { buildSolidModalProps } from '@/utils/modal';
import { notify } from '@/utils/notify';

const PLATFORM_OPTIONS: Array<{ label: string; value: ReleasePlatform }> = [
  { label: 'Windows x86_64', value: 'windows-x86_64' },
  { label: 'macOS Apple Silicon (aarch64)', value: 'macos-aarch64' },
  { label: 'macOS Intel (x86_64)', value: 'macos-x86_64' },
];

export const ReleasesPage: React.FC = () => {
  const actionRef = useRef<ActionType>();
  const [platformFilter, setPlatformFilter] = useState<'all' | ReleasePlatform>('all');
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<AppReleaseItem | null>(null);

  const handleDelete = async (id: string) => {
    await adminApi.deleteRelease(id);
    notify.success('版本记录已删除');
    await actionRef.current?.reload();
  };

  const columns: ProColumns<AppReleaseItem>[] = [
    {
      title: '目标平台',
      dataIndex: 'platform',
      render: (_, record) => <Tag color="blue">{record.platform}</Tag>,
    },
    {
      title: '版本号',
      dataIndex: 'version',
      render: (_, record) => <strong>v{record.version}</strong>,
    },
    {
      title: '最低兼容版本',
      dataIndex: 'minRequiredVersion',
      render: (_, record) => `v${record.minRequiredVersion}`,
    },
    {
      title: '强制更新',
      dataIndex: 'isForce',
      render: (_, record) =>
        record.isForce ? <Tag color="error">强制升级</Tag> : <Tag>可选更新</Tag>,
    },
    {
      title: 'OSS 长期路径',
      dataIndex: 'ossObjectKey',
      ellipsis: true,
      copyable: true,
    },
    {
      title: '状态',
      dataIndex: 'status',
      render: (_, record) => (
        <Tag color={record.status === 'published' ? 'success' : 'default'}>
          {record.status === 'published' ? '已发布' : '草稿'}
        </Tag>
      ),
    },
    {
      title: '发布时间',
      dataIndex: 'publishedAt',
      render: (_, record) => formatDateTime(record.publishedAt),
    },
    {
      title: '操作',
      valueType: 'option',
      render: (_, record) => [
        <Button
          key="edit"
          type="link"
          size="small"
          onClick={() => {
            setEditing(record);
            setModalOpen(true);
          }}
        >
          编辑
        </Button>,
        <Popconfirm
          key="delete"
          title="确认删除该版本记录？"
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
    <PageContainer
      title="双端版本发布管理（Tauri Updater）"
      extra={[
        <Segmented
          key="platform"
          value={platformFilter}
          onChange={(val) => {
            setPlatformFilter(val as 'all' | ReleasePlatform);
            void actionRef.current?.reload();
          }}
          options={[{ label: '全部平台', value: 'all' }, ...PLATFORM_OPTIONS]}
        />,
      ]}
    >
      <ProTable<AppReleaseItem>
        actionRef={actionRef}
        rowKey="id"
        search={false}
        params={{ platformFilter }}
        columns={columns}
        toolBarRender={() => [
          <Button
            key="create"
            type="primary"
            icon={<PlusOutlined />}
            onClick={() => {
              setEditing(null);
              setModalOpen(true);
            }}
          >
            新增版本元数据
          </Button>,
        ]}
        request={async () => {
          const items = await adminApi.listReleases(
            platformFilter === 'all' ? undefined : platformFilter,
          );
          return { data: items, total: items.length, success: true };
        }}
      />

      <ModalForm<AppReleaseSavePayload>
        title={editing ? `编辑版本 · ${editing.platform} v${editing.version}` : '新增双端发布版本'}
        open={modalOpen}
        modalProps={buildSolidModalProps(() => setModalOpen(false))}
        initialValues={
          editing ?? {
            platform: 'windows-x86_64',
            version: '1.0.0',
            minRequiredVersion: '1.0.0',
            isForce: false,
            status: 'published',
            ossObjectKey: 'assets/releases/windows-x86_64/1.0.0/ozon-toolbox-setup.nsis.zip',
          }
        }
        onFinish={async (values) => {
          const payload: AppReleaseSavePayload = {
            ...values,
            version: values.version.trim(),
            minRequiredVersion: values.minRequiredVersion.trim(),
            ossObjectKey: values.ossObjectKey.trim(),
            downloadUrl: values.downloadUrl.trim(),
            ed25519Signature: values.ed25519Signature.trim(),
          };
          if (editing) {
            await adminApi.updateRelease(editing.id, payload);
            notify.success('版本元数据已更新');
          } else {
            await adminApi.createRelease(payload);
            notify.success('版本元数据已创建');
          }
          setModalOpen(false);
          await actionRef.current?.reload();
          return true;
        }}
      >
        <ProFormSelect
          name="platform"
          label="目标平台"
          options={PLATFORM_OPTIONS}
          rules={[{ required: true }]}
        />
        <ProFormText
          name="version"
          label="SemVer 版本号"
          placeholder="例如：1.0.1"
          rules={[{ required: true, message: '请输入版本号' }]}
        />
        <ProFormText
          name="minRequiredVersion"
          label="最低要求版本（低于此版本将触发 426 强制升级）"
          placeholder="例如：1.0.0"
          rules={[{ required: true, message: '请输入最低要求版本' }]}
        />
        <ProFormSwitch name="isForce" label="是否标记为强制更新" />
        <ProFormText
          name="ossObjectKey"
          label="阿里云 OSS 长期对象路径"
          placeholder="assets/releases/windows-x86_64/1.0.1/..."
          rules={[{ required: true, message: '请输入 OSS 对象路径' }]}
        />
        <ProFormText
          name="downloadUrl"
          label="安装包下载地址（OSS / CDN URL）"
          placeholder="https://oss.example.com/assets/releases/..."
          rules={[{ required: true, message: '请输入下载地址' }]}
        />
        <ProFormTextArea
          name="ed25519Signature"
          label="Tauri Ed25519 更新签名（.sig 内容）"
          fieldProps={{ rows: 2 }}
          rules={[{ required: true, message: '请输入 Ed25519 签名' }]}
        />
        <ProFormSelect
          name="status"
          label="发布状态"
          options={[
            { label: '已发布 (published)', value: 'published' },
            { label: '草稿 (draft)', value: 'draft' },
          ]}
          rules={[{ required: true }]}
        />
        <ProFormTextArea
          name="releaseNotes"
          label="更新日志（Release Notes）"
          fieldProps={{ rows: 3 }}
          rules={[{ required: true, message: '请输入更新说明' }]}
        />
      </ModalForm>
    </PageContainer>
  );
};
