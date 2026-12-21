import React, { useEffect, useState } from 'react';
import { FileTextOutlined, InboxOutlined } from '@ant-design/icons';
import {
  Alert,
  Button,
  Col,
  Form,
  Input,
  Modal,
  Row,
  Select,
  Space,
  Switch,
  Typography,
  Upload,
} from 'antd';
import type { UploadProps } from 'antd';
import { adminApi } from '@/services/adminApi';
import type {
  AppReleaseItem,
  AppReleaseSavePayload,
  ReleasePlatform,
  ReleaseStatus,
  ReleaseUploadResult,
} from '@/types/admin';
import { formatBytes } from '@/utils/format';
import { buildSolidModalProps } from '@/utils/modal';
import { notify } from '@/utils/notify';
import { parseSemVer } from '@/utils/semver';
import { RELEASE_PLATFORMS } from './ReleasePlatformSummary';

export interface ReleaseFormModalProps {
  open: boolean;
  editing: AppReleaseItem | null;
  target?: ReleasePlatform;
  onClose: () => void;
  onSaved: () => Promise<void> | void;
}

async function readTextFile(file: File): Promise<string> {
  if (typeof file.text === 'function') {
    return file.text();
  }
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result ?? ''));
    reader.onerror = () => reject(reader.error ?? new Error('读取文件失败'));
    reader.readAsText(file);
  });
}

export const ReleaseFormModal: React.FC<ReleaseFormModalProps> = ({
  open,
  editing,
  target = 'windows-x86_64',
  onClose,
  onSaved,
}) => {
  const [form] = Form.useForm<AppReleaseSavePayload>();
  const [submitting, setSubmitting] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [uploadMeta, setUploadMeta] = useState<ReleaseUploadResult | null>(null);

  const watchedStatus = Form.useWatch('status', form) as ReleaseStatus | undefined;
  const platform = Form.useWatch('platform', form);
  const version = Form.useWatch('version', form);
  const native = platform?.startsWith('gpui-');
  const formats = native
    ? platform === 'gpui-windows-x86_64' ? '.exe' : '.pkg'
    : '.exe,.msi,.dmg,.zip,.tar.gz,.tgz,.AppImage';

  useEffect(() => {
    if (!open) {
      return;
    }
    setUploadMeta(null);
    if (editing) {
      form.setFieldsValue(editing);
    } else {
      form.setFieldsValue({
        platform: target,
        version: '1.0.0',
        minRequiredVersion: '1.0.0',
        isForce: false,
        status: 'draft',
        ossObjectKey: '',
        downloadUrl: '',
        ed25519Signature: '',
        releaseNotes: '',
      });
    }
  }, [open, editing, form, target]);

  const artifactUploadProps: UploadProps = {
    name: 'file',
    multiple: false,
    showUploadList: false,
    accept: formats,
    customRequest: async (options) => {
      const file = options.file as File;
      const platform = form.getFieldValue('platform');
      const version = (form.getFieldValue('version') || '').trim();
      if (!platform || !parseSemVer(version)) {
        const err = new Error('请先填写目标平台与合法 SemVer 版本号后再上传安装包');
        notify.warning(err.message);
        options.onError?.(err);
        return;
      }
      setUploading(true);
      try {
        const res = await adminApi.uploadReleaseArtifact(platform, version, file);
        setUploadMeta(res);
        form.setFieldsValue({
          ossObjectKey: res.objectKey,
          downloadUrl: res.downloadUrl,
        });
        notify.success(`安装包 ${res.filename} 已直传至 OSS 长期目录`);
        options.onSuccess?.(res);
      } catch (err) {
        options.onError?.(err as Error);
      } finally {
        setUploading(false);
      }
    },
  };

  const handleImportSig: UploadProps['beforeUpload'] = async (file) => {
    try {
      const content = (await readTextFile(file)).trim();
      if (!content) {
        notify.warning('所选 .sig 文件内容为空');
        return Upload.LIST_IGNORE;
      }
      form.setFieldsValue({ ed25519Signature: content });
      notify.success(`已导入签名文件 ${file.name}`);
    } catch {
      notify.error('读取 .sig 文件失败');
    }
    return false;
  };

  const handleSubmit = async (values: AppReleaseSavePayload) => {
    setSubmitting(true);
    try {
      const payload: AppReleaseSavePayload = {
        ...values,
        version: values.version.trim(),
        minRequiredVersion: values.minRequiredVersion.trim(),
        ossObjectKey: values.ossObjectKey.trim(),
        downloadUrl: values.downloadUrl.trim(),
        ed25519Signature: (values.ed25519Signature ?? '').trim(),
        releaseNotes: values.releaseNotes.trim(),
      };
      if (editing) {
        await adminApi.updateRelease(editing.id, payload);
        notify.success('版本元数据已更新');
      } else {
        await adminApi.createRelease(payload);
        notify.success('版本元数据已创建');
      }
      onClose();
      await onSaved();
    } finally {
      setSubmitting(false);
    }
  };

  const requireSignature = (watchedStatus ?? 'published') === 'published';
  const modal = buildSolidModalProps(onClose);

  return (
    <Modal
      {...modal}
      centered
      styles={{
        ...modal.styles,
        body: { maxHeight: 'calc(100dvh - 160px)', overflowY: 'auto', padding: '4px 8px 0 2px' },
      }}
      title={editing ? `编辑版本 · ${editing.platform} v${editing.version}` : '新增双端发布版本'}
      open={open}
      width={680}
      confirmLoading={submitting}
      okButtonProps={{ disabled: uploading }}
      okText={editing ? '保存修改' : '确认创建'}
      onOk={() => form.submit()}
    >
      <Form form={form} layout="vertical" onFinish={(vals) => void handleSubmit(vals)}>
        <Row gutter={12}>
          <Col xs={24} sm={12}>
            <Form.Item name="platform" label="目标平台" rules={[{ required: true }]}>
              <Select
                options={RELEASE_PLATFORMS}
                disabled={Boolean(editing) || uploading}
                onChange={() => {
                  setUploadMeta(null);
                  form.setFieldsValue({ ossObjectKey: '', downloadUrl: '', ed25519Signature: '' });
                }}
              />
            </Form.Item>
          </Col>
          <Col xs={24} sm={12}>
            <Form.Item
              name="version"
              label="SemVer 版本号"
              rules={[
                { required: true, message: '请输入版本号' },
                {
                  validator: (_: unknown, val: string) =>
                    !val || parseSemVer(val)
                      ? Promise.resolve()
                      : Promise.reject(new Error('需符合 SemVer（如 1.0.1）')),
                },
              ]}
            >
              <Input placeholder="例如：1.0.1" disabled={Boolean(editing) || uploading} />
            </Form.Item>
          </Col>
        </Row>

        <Row gutter={12}>
          <Col xs={24} sm={10}>
            <Form.Item
              name="minRequiredVersion"
              label="最低兼容版本（触发 426 强升阈值）"
              rules={[
                { required: true, message: '请输入最低兼容版本' },
                {
                  validator: (_: unknown, val: string) =>
                    !val || parseSemVer(val)
                      ? Promise.resolve()
                      : Promise.reject(new Error('需符合 SemVer')),
                },
              ]}
            >
              <Input placeholder="例如：1.0.0" />
            </Form.Item>
          </Col>
          <Col xs={12} sm={7}>
            <Form.Item name="status" label="发布状态" rules={[{ required: true }]}>
              <Select
                options={[
                  { label: '草稿 (draft)', value: 'draft' },
                  { label: '已发布 (published)', value: 'published' },
                ]}
              />
            </Form.Item>
          </Col>
          <Col xs={12} sm={7}>
            <Form.Item name="isForce" label="强制更新" valuePropName="checked">
              <Switch checkedChildren="强制" unCheckedChildren="可选" />
            </Form.Item>
          </Col>
        </Row>

        <Form.Item label="直传安装包至 OSS 长期目录（≤ 300MB）">
          <Upload.Dragger {...artifactUploadProps} disabled={uploading}>
            <p className="ant-upload-drag-icon" style={{ marginBottom: 4 }}>
              <InboxOutlined style={{ fontSize: 30 }} />
            </p>
            <p className="ant-upload-text">
              {uploading ? '正在上传至 OSS...' : '点击或拖拽安装包文件至此区域直传'}
            </p>
            <p className="ant-upload-hint">
              支持 {formats.split(',').join(' / ')}，上传后自动回填路径
            </p>
          </Upload.Dragger>
          {uploadMeta ? (
            <Alert
              type="success"
              showIcon
              style={{ marginTop: 8 }}
              message={`已上传：${uploadMeta.filename} (${formatBytes(uploadMeta.fileSize)})`}
              description={
                <Typography.Text code style={{ fontSize: 11 }}>
                  SHA-256: {uploadMeta.sha256}
                </Typography.Text>
              }
            />
          ) : null}
        </Form.Item>

        <Form.Item
          name="ossObjectKey"
          label="安装包对象路径"
          rules={[{ required: true, message: '请上传安装包或填写 OSS 对象路径' }]}
        >
          <Input placeholder={`assets/releases/${platform}/${version || '1.0.0'}/...`} />
        </Form.Item>

        <Form.Item
          name="downloadUrl"
          label="安装包下载地址（oss:// 长期动态签发或外链 CDN URL）"
          rules={[{ required: true, message: '请上传安装包或填写下载地址' }]}
        >
          <Input placeholder="oss://assets/releases/... 或 https://..." />
        </Form.Item>

        <Form.Item
          label={
            <Space size="small">
              <span>{native ? 'GPUI Minisign' : 'Tauri Ed25519'} 更新签名（.sig 内容）</span>
              <Upload
                accept=".sig,.txt"
                showUploadList={false}
                beforeUpload={handleImportSig}
              >
                <Button size="small" icon={<FileTextOutlined />} type="dashed">
                  导入 .sig 文件
                </Button>
              </Upload>
            </Space>
          }
          name="ed25519Signature"
          rules={
            requireSignature
              ? [{ required: true, message: '发布状态必须填写或导入 Ed25519 .sig 签名' }]
              : []
          }
        >
          <Input.TextArea
            rows={2}
            placeholder={
              requireSignature
                ? '已发布状态必填：请粘贴或导入 .sig 签名文件'
                : '草稿状态可选：可先保存草稿，补全 .sig 后再发布'
            }
          />
        </Form.Item>

        <Form.Item
          name="releaseNotes"
          label="更新日志（Release Notes）"
          rules={[{ required: true, message: '请输入更新说明' }]}
        >
          <Input.TextArea rows={3} placeholder="描述本版本新增特性与修复项" />
        </Form.Item>
      </Form>
    </Modal>
  );
};
