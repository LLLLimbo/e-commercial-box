import React, { useRef, useState } from 'react';
import { PlusOutlined, ThunderboltOutlined } from '@ant-design/icons';
import {
  ModalForm,
  PageContainer,
  ProFormDigit,
  ProFormSelect,
  ProFormSwitch,
  ProFormText,
  ProFormTextArea,
  ProTable,
  type ActionType,
  type ProColumns,
} from '@ant-design/pro-components';
import { Button, Popconfirm, Segmented, Space, Switch, Tag } from 'antd';
import { adminApi } from '@/services/adminApi';
import type {
  AiProviderItem,
  AiProviderSavePayload,
  CircuitState,
  PoolType,
  ProviderProtocol,
} from '@/types/admin';
import { buildSolidModalProps } from '@/utils/modal';
import { notify } from '@/utils/notify';

const CIRCUIT_TAG_COLOR: Record<CircuitState, string> = {
  CLOSED: 'success',
  HALF_OPEN: 'warning',
  OPEN: 'error',
};

const PROTOCOL_OPTIONS: Array<{ label: string; value: ProviderProtocol }> = [
  { label: 'openai_responses (LLM)', value: 'openai_responses' },
  { label: 'openai_chat (LLM)', value: 'openai_chat' },
  { label: 'anthropic_messages (LLM)', value: 'anthropic_messages' },
  { label: 'gemini_native (LLM / 生图)', value: 'gemini_native' },
  { label: 'gemini_proxy (生图)', value: 'gemini_proxy' },
  { label: 'openai_images (生图)', value: 'openai_images' },
  { label: 'evolink_tasks (异步生图)', value: 'evolink_tasks' },
];

interface ProviderFormValues {
  name: string;
  poolType: PoolType;
  protocol: ProviderProtocol;
  baseUrl: string;
  apiKey?: string;
  modelId: string;
  priority: number;
  weight: number;
  maxConcurrency: number;
  enabled: boolean;
  extraConfigJson: string;
}

export const ProvidersPage: React.FC = () => {
  const actionRef = useRef<ActionType>();
  const [poolFilter, setPoolFilter] = useState<'all' | PoolType>('all');
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<AiProviderItem | null>(null);

  const handleToggleEnabled = async (record: AiProviderItem, enabled: boolean) => {
    await adminApi.updateProvider(record.id, { enabled });
    notify.success(enabled ? `已启用切流：${record.name}` : `已摘除流量：${record.name}`);
    await actionRef.current?.reload();
  };

  const handleResetCircuit = async (record: AiProviderItem) => {
    await adminApi.resetProviderCircuit(record.id);
    notify.success(`已重置 ${record.name} 熔断器为 CLOSED`);
    await actionRef.current?.reload();
  };

  const handleDelete = async (id: string) => {
    await adminApi.deleteProvider(id);
    notify.success('供应商配置已删除');
    await actionRef.current?.reload();
  };

  const columns: ProColumns<AiProviderItem>[] = [
    {
      title: '名称',
      dataIndex: 'name',
    },
    {
      title: '路由池',
      dataIndex: 'poolType',
      render: (_, record) => (
        <Tag color={record.poolType === 'llm_vision' ? 'blue' : 'purple'}>
          {record.poolType}
        </Tag>
      ),
    },
    {
      title: '协议',
      dataIndex: 'protocol',
      render: (_, record) => <Tag>{record.protocol}</Tag>,
    },
    {
      title: '模型 ID',
      dataIndex: 'modelId',
      copyable: true,
    },
    {
      title: '优先级 / 权重 / 并发',
      render: (_, record) => `P${record.priority} / W:${record.weight} / C:${record.maxConcurrency}`,
    },
    {
      title: '熔断状态',
      dataIndex: 'circuitState',
      render: (_, record) => (
        <Space size={4}>
          <Tag color={CIRCUIT_TAG_COLOR[record.circuitState]}>{record.circuitState}</Tag>
          {record.p95LatencyMs ? <span>{record.p95LatencyMs}ms</span> : null}
        </Space>
      ),
    },
    {
      title: '热切流开关',
      dataIndex: 'enabled',
      render: (_, record) => (
        <Switch
          checked={record.enabled}
          checkedChildren="启用"
          unCheckedChildren="停用"
          onChange={(checked) => void handleToggleEnabled(record, checked)}
        />
      ),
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
        record.circuitState !== 'CLOSED' ? (
          <Popconfirm
            key="reset"
            title="确认手动恢复该供应商熔断器为 CLOSED？"
            onConfirm={() => void handleResetCircuit(record)}
          >
            <Button type="link" size="small" icon={<ThunderboltOutlined />}>
              重置熔断
            </Button>
          </Popconfirm>
        ) : null,
        <Popconfirm
          key="delete"
          title="确认删除该供应商通道？"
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
      title="AI 供应商与路由池监控"
      extra={[
        <Segmented
          key="pool-filter"
          value={poolFilter}
          onChange={(val) => {
            setPoolFilter(val as 'all' | PoolType);
            void actionRef.current?.reload();
          }}
          options={[
            { label: '全部池', value: 'all' },
            { label: 'llm_vision（识别/规划/分镜）', value: 'llm_vision' },
            { label: 'image_gen（生图/重绘）', value: 'image_gen' },
          ]}
        />,
      ]}
    >
      <ProTable<AiProviderItem>
        actionRef={actionRef}
        rowKey="id"
        search={false}
        params={{ poolFilter }}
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
            新增供应商通道
          </Button>,
        ]}
        request={async () => {
          const items = await adminApi.listProviders(
            poolFilter === 'all' ? undefined : poolFilter,
          );
          return { data: items, total: items.length, success: true };
        }}
      />

      <ModalForm<ProviderFormValues>
        title={editing ? `编辑供应商 · ${editing.name}` : '新增上游供应商通道'}
        open={modalOpen}
        modalProps={buildSolidModalProps(() => setModalOpen(false))}
        initialValues={
          editing
            ? {
                name: editing.name,
                poolType: editing.poolType,
                protocol: editing.protocol,
                baseUrl: editing.baseUrl,
                modelId: editing.modelId,
                priority: editing.priority,
                weight: editing.weight,
                maxConcurrency: editing.maxConcurrency,
                enabled: editing.enabled,
                extraConfigJson: JSON.stringify(editing.extraConfig ?? {}, null, 2),
              }
            : {
                poolType: 'llm_vision',
                protocol: 'openai_responses',
                priority: 1,
                weight: 100,
                maxConcurrency: 10,
                enabled: true,
                extraConfigJson: '{}',
              }
        }
        onFinish={async (values) => {
          let extraConfig: Record<string, unknown> = {};
          if (values.extraConfigJson && values.extraConfigJson.trim()) {
            try {
              extraConfig = JSON.parse(values.extraConfigJson) as Record<string, unknown>;
            } catch {
              notify.error('扩展配置必须是合法 JSON 格式');
              return false;
            }
          }
          const payload: AiProviderSavePayload = {
            name: values.name.trim(),
            poolType: values.poolType,
            protocol: values.protocol,
            baseUrl: values.baseUrl.trim(),
            apiKey: values.apiKey?.trim() || undefined,
            modelId: values.modelId.trim(),
            priority: values.priority,
            weight: values.weight,
            maxConcurrency: values.maxConcurrency,
            enabled: values.enabled,
            extraConfig,
          };
          if (editing) {
            await adminApi.updateProvider(editing.id, payload);
            notify.success('供应商配置已更新');
          } else {
            await adminApi.createProvider(payload);
            notify.success('供应商通道已创建');
          }
          setModalOpen(false);
          await actionRef.current?.reload();
          return true;
        }}
      >
        <ProFormText
          name="name"
          label="通道名称"
          rules={[{ required: true, message: '请输入名称' }]}
        />
        <ProFormSelect
          name="poolType"
          label="所属路由池"
          options={[
            { label: 'llm_vision（推理与规划池）', value: 'llm_vision' },
            { label: 'image_gen（生图与重绘池）', value: 'image_gen' },
          ]}
          rules={[{ required: true }]}
        />
        <ProFormSelect
          name="protocol"
          label="接口协议"
          options={PROTOCOL_OPTIONS}
          rules={[{ required: true }]}
        />
        <ProFormText
          name="baseUrl"
          label="Base URL"
          placeholder="https://api.example.com/v1"
          rules={[{ required: true, message: '请输入 Base URL' }]}
        />
        <ProFormText.Password
          name="apiKey"
          label={editing ? `API Key（留空保持不变，当前 ${editing.apiKeyMasked || '已配置'}）` : 'API Key'}
          rules={editing ? [] : [{ required: true, message: '请输入 API Key' }]}
        />
        <ProFormText
          name="modelId"
          label="模型 ID"
          placeholder="例如：gpt-6-luna / gpt-image-2.5-flare"
          rules={[{ required: true, message: '请输入模型 ID' }]}
        />
        <ProFormDigit name="priority" label="主备优先级（越小越优先）" min={1} max={100} rules={[{ required: true }]} />
        <ProFormDigit name="weight" label="同级流量权重" min={1} max={1000} rules={[{ required: true }]} />
        <ProFormDigit name="maxConcurrency" label="最大并发上限" min={1} max={500} rules={[{ required: true }]} />
        <ProFormSwitch name="enabled" label="启用通道" />
        <ProFormTextArea
          name="extraConfigJson"
          label="扩展配置 JSON"
          fieldProps={{ rows: 3 }}
        />
      </ModalForm>
    </PageContainer>
  );
};
