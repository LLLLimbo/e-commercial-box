import React, { useState } from 'react';
import { Alert, Button, Form, Input, Modal, Select, Space, Tag, Typography } from 'antd';
import { adminApi } from '@/services/adminApi';
import type { ReleaseCheckPreviewResponse, ReleasePlatform } from '@/types/admin';
import { buildSolidModalProps } from '@/utils/modal';
import { compareSemVer, parseSemVer } from '@/utils/semver';
import { RELEASE_PLATFORMS } from './ReleasePlatformSummary';

export interface ReleaseCheckModalProps {
  open: boolean;
  target?: ReleasePlatform;
  onClose: () => void;
}

function getDeterminationMeta(
  currentVersion: string,
  result: ReleaseCheckPreviewResponse,
): { type: 'success' | 'info' | 'error'; tagColor: string; label: string; desc: string } {
  if (!result.hasUpdate || !result.update) {
    return {
      type: 'success',
      tagColor: 'success',
      label: '已是最新 (204)',
      desc: '当前客户端版本已不低于最新已发布版本，服务端返回无更新。',
    };
  }
  const forceUpgrade =
    result.update.isForce ||
    compareSemVer(currentVersion, result.update.minRequiredVersion) < 0;
  if (forceUpgrade) {
    return {
      type: 'error',
      tagColor: 'error',
      label: '触发 426 强制升级',
      desc: `发现新版 v${result.update.version}（最低兼容 v${result.update.minRequiredVersion}），客户端需强制升级后方可使用。`,
    };
  }
  return {
    type: 'info',
    tagColor: 'processing',
    label: '发现可选更新',
    desc: `发现新版 v${result.update.version}，客户端将弹窗提示用户可选安装更新。`,
  };
}

export const ReleaseCheckModal: React.FC<ReleaseCheckModalProps> = ({ open, target, onClose }) => {
  const [form] = Form.useForm<{ platform: ReleasePlatform; currentVersion: string }>();
  const [loading, setLoading] = useState(false);
  const [testedVersion, setTestedVersion] = useState('0.9.0');
  const [result, setResult] = useState<ReleaseCheckPreviewResponse | null>(null);

  const handleRunCheck = async (values: { platform: ReleasePlatform; currentVersion: string }) => {
    setLoading(true);
    try {
      const version = values.currentVersion.trim();
      const res = await adminApi.previewReleaseCheck({
        platform: values.platform,
        currentVersion: version,
      });
      setTestedVersion(version);
      setResult(res);
    } finally {
      setLoading(false);
    }
  };

  const determination = result ? getDeterminationMeta(testedVersion, result) : null;

  return (
    <Modal
      {...buildSolidModalProps(() => {
        setResult(null);
        onClose();
      })}
      title="测试客户端更新检测"
      open={open}
      footer={null}
      width={620}
    >
      <Form
        form={form}
        layout="vertical"
        initialValues={{ platform: target ?? 'windows-x86_64', currentVersion: '0.9.0' }}
        preserve={false}
        onValuesChange={() => setResult(null)}
        onFinish={(vals) => void handleRunCheck(vals)}
      >
        <Space align="start" wrap style={{ width: '100%' }}>
          <Form.Item name="platform" label="目标平台" rules={[{ required: true }]}>
            <Select style={{ width: 240 }} options={RELEASE_PLATFORMS} />
          </Form.Item>
          <Form.Item
            name="currentVersion"
            label="模拟当前客户端版本"
            rules={[
              { required: true, message: '请输入模拟版本号' },
              {
                validator: (_: unknown, val: string) =>
                  !val || parseSemVer(val)
                    ? Promise.resolve()
                    : Promise.reject(new Error('请输入合法 SemVer（如 0.9.0）')),
              },
            ]}
          >
            <Input style={{ width: 180 }} placeholder="例如：0.9.0" />
          </Form.Item>
          <Form.Item label=" ">
            <Button type="primary" htmlType="submit" loading={loading}>
              执行检测模拟
            </Button>
          </Form.Item>
        </Space>
      </Form>

      {result && determination ? (
        <Space direction="vertical" size="middle" style={{ width: '100%', marginTop: 8 }}>
          <Alert
            type={determination.type}
            showIcon
            message={
              <Space>
                <span>判定结论：</span>
                <Tag color={determination.tagColor}>{determination.label}</Tag>
              </Space>
            }
            description={determination.desc}
          />
          <div>
            <Typography.Text strong>更新响应 JSON 预览</Typography.Text>
            <pre
              style={{
                marginTop: 8,
                padding: 12,
                background: '#f6f8fa',
                borderRadius: 8,
                maxHeight: 240,
                overflow: 'auto',
                fontSize: 12,
              }}
            >
              {JSON.stringify(result.update ?? { status: 204, message: 'No update available' }, null, 2)}
            </pre>
          </div>
        </Space>
      ) : null}
    </Modal>
  );
};
