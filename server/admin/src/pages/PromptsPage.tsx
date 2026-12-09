import React, { useEffect, useMemo, useState } from 'react';
import { EyeOutlined, RollbackOutlined, SaveOutlined } from '@ant-design/icons';
import { PageContainer, ProCard } from '@ant-design/pro-components';
import {
  Alert,
  Button,
  Drawer,
  Input,
  Menu,
  Popconfirm,
  Segmented,
  Space,
  Spin,
  Tag,
  Typography,
} from 'antd';
import { adminApi } from '@/services/adminApi';
import type { PromptKey, PromptPreviewResponse, PromptTemplateItem } from '@/types/admin';
import { formatDateTime } from '@/utils/format';
import { notify } from '@/utils/notify';

const PROMPT_KEY_LABELS: Record<PromptKey, string> = {
  grounding: 'Grounding · 事实锚定',
  analysis: 'Analysis · 商品识别',
  planning: 'Planning · 内容规划',
  direction: 'Direction · 视觉分镜',
  image: 'Image · 生图执行',
  review: 'Review · 合规校对',
  composition: 'Composition · 套装规则',
};

export const PromptsPage: React.FC = () => {
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [templates, setTemplates] = useState<PromptTemplateItem[]>([]);
  const [activeKey, setActiveKey] = useState<PromptKey>('grounding');
  const [draftMap, setDraftMap] = useState<Partial<Record<PromptKey, string>>>({});
  const [showDefault, setShowDefault] = useState(false);

  const [previewOpen, setPreviewOpen] = useState(false);
  const [previewMode, setPreviewMode] = useState<'single' | 'composition'>('single');
  const [sampleTitle, setSampleTitle] = useState('');
  const [sampleSpecs, setSampleSpecs] = useState('');
  const [sampleMembers, setSampleMembers] = useState('粉底刷 1 件, 散粉刷 1 件, 眼影刷 3 件');
  const [previewLoading, setPreviewLoading] = useState(false);
  const [previewResult, setPreviewResult] = useState<PromptPreviewResponse | null>(null);

  const loadTemplates = async () => {
    setLoading(true);
    try {
      const list = await adminApi.listPrompts();
      setTemplates(list);
      const nextDrafts: Partial<Record<PromptKey, string>> = {};
      list.forEach((item) => {
        nextDrafts[item.key] = item.content;
      });
      setDraftMap(nextDrafts);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void loadTemplates();
  }, []);

  const currentTpl = useMemo(
    () => templates.find((t) => t.key === activeKey),
    [templates, activeKey],
  );
  const currentDraft = draftMap[activeKey] ?? currentTpl?.content ?? '';
  const isDirty = currentTpl ? currentDraft !== currentTpl.content : false;

  const handleSave = async () => {
    setSaving(true);
    try {
      const updated = await adminApi.updatePrompt(activeKey, currentDraft);
      setTemplates((prev) => prev.map((t) => (t.key === activeKey ? updated : t)));
      notify.success(`模板 ${activeKey} 已保存（v${updated.version}）`);
    } finally {
      setSaving(false);
    }
  };

  const handleResetDefault = async () => {
    setSaving(true);
    try {
      const updated = await adminApi.resetPrompt(activeKey);
      setTemplates((prev) => prev.map((t) => (t.key === activeKey ? updated : t)));
      setDraftMap((prev) => ({ ...prev, [activeKey]: updated.content }));
      notify.success(`模板 ${activeKey} 已恢复内置默认`);
    } finally {
      setSaving(false);
    }
  };

  const runPreview = async (modeOverride?: 'single' | 'composition') => {
    const mode = modeOverride ?? previewMode;
    setPreviewLoading(true);
    try {
      const result = await adminApi.previewPrompt({
        mode,
        key: activeKey,
        contentOverride: currentDraft,
        sampleTitle: sampleTitle || undefined,
        sampleSpecs: sampleSpecs || undefined,
        sampleMembers: mode === 'composition' ? sampleMembers : undefined,
      });
      setPreviewResult(result);
    } finally {
      setPreviewLoading(false);
    }
  };

  const openPreviewDrawer = () => {
    const defaultMode: 'single' | 'composition' =
      activeKey === 'composition' ? 'composition' : 'single';
    setPreviewMode(defaultMode);
    setPreviewOpen(true);
    void runPreview(defaultMode);
  };

  return (
    <PageContainer title="系统提示词安全管理">
      <Alert
        type="error"
        showIcon
        style={{ marginBottom: 16 }}
        message="核心安全红线：系统提示词与拼装指令仅限管理员内部编辑调试，任何客户端 API、生图事件或导出清单文件严禁返回系统提示词原文。"
      />

      <Spin spinning={loading}>
        <ProCard split="vertical" bordered>
          <ProCard colSpan="240px" bodyStyle={{ padding: '8px 0' }}>
            <Menu
              mode="inline"
              selectedKeys={[activeKey]}
              onClick={({ key }) => setActiveKey(key as PromptKey)}
              items={(Object.keys(PROMPT_KEY_LABELS) as PromptKey[]).map((k) => ({
                key: k,
                label: PROMPT_KEY_LABELS[k],
              }))}
            />
          </ProCard>

          <ProCard
            headStyle={{ flexWrap: 'wrap', rowGap: 8, columnGap: 12 }}
            title={
              <Space size="small" style={{ whiteSpace: 'nowrap' }}>
                <span>{PROMPT_KEY_LABELS[activeKey]}</span>
                {currentTpl ? <Tag color="blue">v{currentTpl.version}</Tag> : null}
                {isDirty ? <Tag color="warning">未保存修改</Tag> : null}
              </Space>
            }
            extra={
              <Space wrap size="small">
                <Button size="small" onClick={() => setShowDefault((prev) => !prev)}>
                  {showDefault ? '隐藏内置默认' : '对比内置默认'}
                </Button>
                <Button size="small" icon={<EyeOutlined />} onClick={openPreviewDrawer}>
                  示例拼装预览
                </Button>
                <Popconfirm
                  title="确认恢复该模板为内置默认内容？"
                  onConfirm={() => void handleResetDefault()}
                >
                  <Button size="small" icon={<RollbackOutlined />} loading={saving}>
                    恢复默认
                  </Button>
                </Popconfirm>
                <Button
                  size="small"
                  type="primary"
                  icon={<SaveOutlined />}
                  loading={saving}
                  disabled={!isDirty}
                  onClick={() => void handleSave()}
                >
                  保存模板
                </Button>
              </Space>
            }
          >
            {currentTpl ? (
              <Typography.Paragraph type="secondary" style={{ marginBottom: 12 }}>
                最近更新人：{currentTpl.updatedBy || 'system'} · 更新时间：
                {formatDateTime(currentTpl.updatedAt)}
              </Typography.Paragraph>
            ) : null}

            <Input.TextArea
              rows={14}
              value={currentDraft}
              onChange={(e) =>
                setDraftMap((prev) => ({ ...prev, [activeKey]: e.target.value }))
              }
              style={{ fontFamily: 'monospace', fontSize: 13 }}
              aria-label="系统提示词编辑器"
            />

            {showDefault && currentTpl ? (
              <div style={{ marginTop: 16 }}>
                <Typography.Text strong>内置默认模板参考（只读）：</Typography.Text>
                <Input.TextArea
                  rows={6}
                  readOnly
                  value={currentTpl.defaultContent}
                  style={{ marginTop: 8, fontFamily: 'monospace', background: '#fafafa' }}
                />
              </div>
            ) : null}
          </ProCard>
        </ProCard>
      </Spin>

      <Drawer
        title="管理员专用 · 提示词拼装示例预览"
        width={640}
        open={previewOpen}
        onClose={() => setPreviewOpen(false)}
        extra={
          <Button type="primary" loading={previewLoading} onClick={() => void runPreview()}>
            重新拼装预览
          </Button>
        }
      >
        <Space direction="vertical" size="middle" style={{ width: '100%' }}>
          <Segmented
            value={previewMode}
            onChange={(val) => {
              const mode = val as 'single' | 'composition';
              setPreviewMode(mode);
              void runPreview(mode);
            }}
            options={[
              { label: '单品示例拼装 (single)', value: 'single' },
              { label: '套装示例拼装 (composition)', value: 'composition' },
            ]}
          />

          <Input
            addonBefore="示例商品标题"
            placeholder="留空使用默认单品/套装示例"
            value={sampleTitle}
            onChange={(e) => setSampleTitle(e.target.value)}
          />
          <Input
            addonBefore="示例商品规格"
            placeholder="例如：材质 304不锈钢，容量 500ml"
            value={sampleSpecs}
            onChange={(e) => setSampleSpecs(e.target.value)}
          />
          {previewMode === 'composition' ? (
            <Input
              addonBefore="套装成员列表"
              value={sampleMembers}
              onChange={(e) => setSampleMembers(e.target.value)}
            />
          ) : null}

          <Spin spinning={previewLoading}>
            {previewResult ? (
              <Space direction="vertical" size="small" style={{ width: '100%' }}>
                {previewResult.sections.map((sec) => (
                  <ProCard key={sec.title} title={sec.title} size="small" bordered>
                    <pre style={{ margin: 0, whiteSpace: 'pre-wrap', fontSize: 12 }}>
                      {sec.content}
                    </pre>
                  </ProCard>
                ))}
              </Space>
            ) : null}
          </Spin>
        </Space>
      </Drawer>
    </PageContainer>
  );
};
