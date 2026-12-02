import React, { useRef, useState } from 'react';
import { PlusOutlined } from '@ant-design/icons';
import {
  ModalForm,
  PageContainer,
  ProFormDateTimeRangePicker,
  ProFormSelect,
  ProFormSwitch,
  ProFormText,
  ProFormTextArea,
  ProTable,
  type ActionType,
  type ProColumns,
} from '@ant-design/pro-components';
import { Button, Popconfirm, Tag } from 'antd';
import { adminApi } from '@/services/adminApi';
import type {
  AnnouncementDisplayMode,
  AnnouncementItem,
  AnnouncementLevel,
  AnnouncementSavePayload,
  AnnouncementStatus,
} from '@/types/admin';
import { formatDateTime } from '@/utils/format';
import { buildSolidModalProps } from '@/utils/modal';
import { notify } from '@/utils/notify';

interface AnnouncementFormValues {
  title: string;
  bodyMd: string;
  level: AnnouncementLevel;
  displayMode: AnnouncementDisplayMode;
  isPinned: boolean;
  timeRange: [string, string];
  status: AnnouncementStatus;
}

const LEVEL_COLOR: Record<AnnouncementLevel, string> = {
  info: 'blue',
  warning: 'warning',
  urgent: 'error',
};

const STATUS_COLOR: Record<AnnouncementStatus, string> = {
  draft: 'default',
  published: 'success',
  offline: 'error',
};

export const AnnouncementsPage: React.FC = () => {
  const actionRef = useRef<ActionType>();
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<AnnouncementItem | null>(null);

  const handleDelete = async (id: string) => {
    await adminApi.deleteAnnouncement(id);
    notify.success('公告已删除');
    await actionRef.current?.reload();
  };

  const columns: ProColumns<AnnouncementItem>[] = [
    {
      title: '公告标题',
      dataIndex: 'title',
      ellipsis: true,
    },
    {
      title: '级别',
      dataIndex: 'level',
      render: (_, record) => <Tag color={LEVEL_COLOR[record.level]}>{record.level}</Tag>,
    },
    {
      title: '展示形式',
      dataIndex: 'displayMode',
      render: (_, record) => <Tag>{record.displayMode}</Tag>,
    },
    {
      title: '置顶',
      dataIndex: 'isPinned',
      render: (_, record) => (record.isPinned ? <Tag color="gold">置顶</Tag> : '-'),
    },
    {
      title: '生效时间窗',
      render: (_, record) =>
        `${formatDateTime(record.startsAt)} ~ ${formatDateTime(record.endsAt)}`,
    },
    {
      title: '状态',
      dataIndex: 'status',
      render: (_, record) => <Tag color={STATUS_COLOR[record.status]}>{record.status}</Tag>,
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
          title="确认删除该公告？"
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
    <PageContainer title="客户端公告管理">
      <ProTable<AnnouncementItem>
        actionRef={actionRef}
        rowKey="id"
        search={false}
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
            发布新公告
          </Button>,
        ]}
        request={async (params) => {
          const res = await adminApi.listAnnouncements({
            page: params.current,
            pageSize: params.pageSize,
          });
          return { data: res.items, total: res.total, success: true };
        }}
      />

      <ModalForm<AnnouncementFormValues>
        title={editing ? `编辑公告 · ${editing.title}` : '新建客户端公告'}
        open={modalOpen}
        modalProps={buildSolidModalProps(() => setModalOpen(false))}
        initialValues={
          editing
            ? {
                title: editing.title,
                bodyMd: editing.bodyMd,
                level: editing.level,
                displayMode: editing.displayMode,
                isPinned: editing.isPinned,
                timeRange: [editing.startsAt, editing.endsAt],
                status: editing.status,
              }
            : {
                level: 'info',
                displayMode: 'banner',
                isPinned: false,
                status: 'published',
                timeRange: [new Date().toISOString(), new Date(Date.now() + 7 * 86400_000).toISOString()],
              }
        }
        onFinish={async (values) => {
          const payload: AnnouncementSavePayload = {
            title: values.title.trim(),
            bodyMd: values.bodyMd,
            level: values.level,
            displayMode: values.displayMode,
            isPinned: values.isPinned,
            startsAt: new Date(values.timeRange[0]).toISOString(),
            endsAt: new Date(values.timeRange[1]).toISOString(),
            status: values.status,
          };
          if (editing) {
            await adminApi.updateAnnouncement(editing.id, payload);
            notify.success('公告已更新');
          } else {
            await adminApi.createAnnouncement(payload);
            notify.success('公告已创建');
          }
          setModalOpen(false);
          await actionRef.current?.reload();
          return true;
        }}
      >
        <ProFormText
          name="title"
          label="公告标题"
          rules={[{ required: true, message: '请输入公告标题' }]}
        />
        <ProFormSelect
          name="level"
          label="公告等级"
          options={[
            { label: '普通提示 (info)', value: 'info' },
            { label: '重要提醒 (warning)', value: 'warning' },
            { label: '紧急通告 (urgent)', value: 'urgent' },
          ]}
          rules={[{ required: true }]}
        />
        <ProFormSelect
          name="displayMode"
          label="客户端展示形式"
          options={[
            { label: '顶部横幅 (banner)', value: 'banner' },
            { label: '启动强弹窗 (modal)', value: 'modal' },
            { label: '仅消息列表 (inbox)', value: 'inbox' },
          ]}
          rules={[{ required: true }]}
        />
        <ProFormDateTimeRangePicker
          name="timeRange"
          label="生效时间窗"
          rules={[{ required: true, message: '请选择生效起止时间' }]}
        />
        <ProFormSelect
          name="status"
          label="发布状态"
          options={[
            { label: '立即发布 (published)', value: 'published' },
            { label: '草稿 (draft)', value: 'draft' },
            { label: '下线 (offline)', value: 'offline' },
          ]}
          rules={[{ required: true }]}
        />
        <ProFormSwitch name="isPinned" label="置顶展示" />
        <ProFormTextArea
          name="bodyMd"
          label="公告正文（支持 Markdown）"
          fieldProps={{ rows: 5 }}
          rules={[{ required: true, message: '请输入公告正文' }]}
        />
      </ModalForm>
    </PageContainer>
  );
};
