import React, { useRef, useState } from 'react';
import { ExperimentOutlined, PlusOutlined } from '@ant-design/icons';
import {
  PageContainer,
  ProTable,
  type ActionType,
  type ProColumns,
} from '@ant-design/pro-components';
import { Button, Popconfirm, Segmented, Tag } from 'antd';
import { ReleaseCheckModal } from '@/components/releases/ReleaseCheckModal';
import { ReleaseDownloadModal } from '@/components/releases/ReleaseDownloadModal';
import { ReleaseFormModal } from '@/components/releases/ReleaseFormModal';
import {
  ReleasePlatformSummary,
} from '@/components/releases/ReleasePlatformSummary';
import { adminApi } from '@/services/adminApi';
import type {
  AppReleaseItem,
  ReleaseDownloadInfo,
  ReleasePlatform,
} from '@/types/admin';
import { formatDateTime } from '@/utils/format';
import { notify } from '@/utils/notify';

export const ReleasesPage: React.FC = () => {
  const actionRef = useRef<ActionType>();
  const [platformFilter, setPlatformFilter] = useState<'all' | ReleasePlatform>('all');
  const [allReleases, setAllReleases] = useState<AppReleaseItem[]>([]);
  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<AppReleaseItem | null>(null);
  const [checkOpen, setCheckOpen] = useState(false);
  const [downloadTarget, setDownloadTarget] = useState<AppReleaseItem | null>(null);
  const [downloadInfo, setDownloadInfo] = useState<ReleaseDownloadInfo | null>(null);

  const reloadAll = async () => {
    await actionRef.current?.reload();
  };

  const handleTogglePublish = async (record: AppReleaseItem) => {
    if (record.status === 'draft' && !record.ed25519Signature.trim()) {
      notify.warning('该草稿尚未填写 Ed25519 签名，请先编辑补全 .sig 签名后再发布');
      setEditing(record);
      setFormOpen(true);
      return;
    }
    const nextStatus = record.status === 'published' ? 'draft' : 'published';
    await adminApi.updateRelease(record.id, { status: nextStatus });
    notify.success(nextStatus === 'published' ? '版本已发布生效' : '版本已撤回为草稿');
    await reloadAll();
  };

  const handleInspectDownload = async (record: AppReleaseItem) => {
    const info = await adminApi.getReleaseDownloadUrl(record.id);
    setDownloadTarget(record);
    setDownloadInfo(info);
  };

  const handleDelete = async (id: string) => {
    await adminApi.deleteRelease(id);
    notify.success('版本记录已删除');
    await reloadAll();
  };

  const columns: ProColumns<AppReleaseItem>[] = [
    {
      title: '目标平台',
      dataIndex: 'platform',
      width: 135,
      onHeaderCell: () => ({ style: { whiteSpace: 'nowrap' } }),
      render: (_, record) => <Tag color="blue">{record.platform}</Tag>,
    },
    {
      title: '版本号',
      dataIndex: 'version',
      width: 84,
      onHeaderCell: () => ({ style: { whiteSpace: 'nowrap' } }),
      render: (_, record) => <strong>v{record.version}</strong>,
    },
    {
      title: '最低兼容版本',
      dataIndex: 'minRequiredVersion',
      width: 118,
      onHeaderCell: () => ({ style: { whiteSpace: 'nowrap' } }),
      render: (_, record) => `v${record.minRequiredVersion}`,
    },
    {
      title: '强制更新',
      dataIndex: 'isForce',
      width: 100,
      onHeaderCell: () => ({ style: { whiteSpace: 'nowrap' } }),
      render: (_, record) =>
        record.isForce ? <Tag color="error">强制升级</Tag> : <Tag>可选更新</Tag>,
    },
    {
      title: 'OSS 长期路径',
      dataIndex: 'ossObjectKey',
      width: 200,
      ellipsis: true,
      copyable: true,
    },
    {
      title: '状态',
      dataIndex: 'status',
      width: 84,
      onHeaderCell: () => ({ style: { whiteSpace: 'nowrap' } }),
      render: (_, record) => (
        <Tag color={record.status === 'published' ? 'success' : 'default'}>
          {record.status === 'published' ? '已发布' : '草稿'}
        </Tag>
      ),
    },
    {
      title: '发布时间',
      dataIndex: 'publishedAt',
      width: 156,
      onHeaderCell: () => ({ style: { whiteSpace: 'nowrap' } }),
      render: (_, record) => formatDateTime(record.publishedAt),
    },
    {
      title: '操作',
      valueType: 'option',
      width: 245,
      fixed: 'right',
      onHeaderCell: () => ({ style: { whiteSpace: 'nowrap' } }),
      render: (_, record) => [
        <Button
          key="toggle-status"
          type="link"
          size="small"
          style={{ paddingInline: 4 }}
          onClick={() => void handleTogglePublish(record)}
        >
          {record.status === 'published' ? '撤回草稿' : '立即发布'}
        </Button>,
        <Button
          key="verify-download"
          type="link"
          size="small"
          style={{ paddingInline: 4 }}
          onClick={() => void handleInspectDownload(record)}
        >
          校验/下载包
        </Button>,
        <Button
          key="edit"
          type="link"
          size="small"
          style={{ paddingInline: 4 }}
          onClick={() => {
            setEditing(record);
            setFormOpen(true);
          }}
        >
          编辑
        </Button>,
        <Popconfirm
          key="delete"
          title="确认删除该版本记录？"
          onConfirm={() => void handleDelete(record.id)}
        >
          <Button type="link" size="small" danger style={{ paddingInline: 4 }}>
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
          options={[
            { label: '全部平台', value: 'all' },
            { label: 'Windows x64', value: 'windows-x86_64' },
            { label: 'macOS ARM64', value: 'macos-aarch64' },
            { label: 'macOS Intel', value: 'macos-x86_64' },
          ]}
        />,
      ]}
    >
      <ReleasePlatformSummary releases={allReleases} />

      <ProTable<AppReleaseItem>
        actionRef={actionRef}
        rowKey="id"
        search={false}
        scroll={{ x: 'max-content' }}
        params={{ platformFilter }}
        columns={columns}
        toolBarRender={() => [
          <Button
            key="check-preview"
            icon={<ExperimentOutlined />}
            onClick={() => setCheckOpen(true)}
          >
            测试更新检测
          </Button>,
          <Button
            key="create"
            type="primary"
            icon={<PlusOutlined />}
            onClick={() => {
              setEditing(null);
              setFormOpen(true);
            }}
          >
            新增版本元数据
          </Button>,
        ]}
        request={async () => {
          const all = await adminApi.listReleases();
          setAllReleases(all);
          const filtered =
            platformFilter === 'all'
              ? all
              : all.filter((item) => item.platform === platformFilter);
          return { data: filtered, total: filtered.length, success: true };
        }}
      />

      <ReleaseFormModal
        open={formOpen}
        editing={editing}
        onClose={() => setFormOpen(false)}
        onSaved={reloadAll}
      />

      <ReleaseCheckModal open={checkOpen} onClose={() => setCheckOpen(false)} />

      <ReleaseDownloadModal
        release={downloadTarget}
        info={downloadInfo}
        onClose={() => {
          setDownloadTarget(null);
          setDownloadInfo(null);
        }}
      />
    </PageContainer>
  );
};
