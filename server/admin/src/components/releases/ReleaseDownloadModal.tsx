import React from 'react';
import { DownloadOutlined } from '@ant-design/icons';
import { Button, Descriptions, Modal, Tag, Typography } from 'antd';
import type { AppReleaseItem, ReleaseDownloadInfo } from '@/types/admin';
import { formatBytes } from '@/utils/format';
import { buildSolidModalProps } from '@/utils/modal';

export interface ReleaseDownloadModalProps {
  release: AppReleaseItem | null;
  info: ReleaseDownloadInfo | null;
  onClose: () => void;
}

export const ReleaseDownloadModal: React.FC<ReleaseDownloadModalProps> = ({
  release,
  info,
  onClose,
}) => (
  <Modal
    {...buildSolidModalProps(onClose)}
    title={`安装包校验与下载 · ${release?.platform ?? ''} v${release?.version ?? ''}`}
    open={Boolean(release && info)}
    width={600}
    footer={[
      <Button key="close" onClick={onClose}>
        关闭
      </Button>,
      info?.exists && info.downloadUrl ? (
        <Button
          key="download"
          type="primary"
          icon={<DownloadOutlined />}
          href={info.downloadUrl}
          target="_blank"
          rel="noreferrer"
        >
          下载安装包
        </Button>
      ) : null,
    ]}
  >
    {info ? (
      <Descriptions bordered column={1} size="small">
        <Descriptions.Item label="OSS 对象校验">
          {info.exists ? (
            <Tag color="success">对象存在且可读</Tag>
          ) : (
            <Tag color="error">OSS 对象不存在</Tag>
          )}
        </Descriptions.Item>
        <Descriptions.Item label="OSS Object Key">
          <Typography.Text copyable>{info.objectKey || '-'}</Typography.Text>
        </Descriptions.Item>
        <Descriptions.Item label="文件大小">
          {info.exists ? formatBytes(info.fileSize) : '-'}
        </Descriptions.Item>
        <Descriptions.Item label="ETag">
          <Typography.Text code>{info.etag || '-'}</Typography.Text>
        </Descriptions.Item>
        <Descriptions.Item label="Content-Type">{info.contentType || '-'}</Descriptions.Item>
        <Descriptions.Item label="临时预签名下载地址">
          {info.exists && info.downloadUrl ? (
            <Typography.Text copyable ellipsis={{ tooltip: info.downloadUrl }} style={{ maxWidth: 380 }}>
              {info.downloadUrl}
            </Typography.Text>
          ) : (
            '-'
          )}
        </Descriptions.Item>
      </Descriptions>
    ) : null}
  </Modal>
);
