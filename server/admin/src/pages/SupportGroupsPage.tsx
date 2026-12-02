import React, { useEffect, useState } from 'react';
import { InboxOutlined, PlusOutlined } from '@ant-design/icons';
import { PageContainer, ProCard } from '@ant-design/pro-components';
import {
  Badge,
  Button,
  Card,
  Col,
  Form,
  Image,
  Input,
  InputNumber,
  List,
  Popconfirm,
  Row,
  Select,
  Space,
  Switch,
  Tag,
  Typography,
  Upload,
} from 'antd';
import type { UploadProps } from 'antd';
import { adminApi } from '@/services/adminApi';
import type { SupportGroupItem, SupportGroupSavePayload } from '@/types/admin';
import { notify } from '@/utils/notify';

export const SupportGroupsPage: React.FC = () => {
  const [form] = Form.useForm<SupportGroupSavePayload>();
  const [groups, setGroups] = useState<SupportGroupItem[]>([]);
  const [selectedId, setSelectedId] = useState<string | 'new'>('new');
  const [saving, setSaving] = useState(false);

  const qrPublicUrl = Form.useWatch('qrPublicUrl', form);
  const previewName = Form.useWatch('name', form);
  const previewTag = Form.useWatch('tag', form);
  const previewDesc = Form.useWatch('description', form);
  const previewStatus = Form.useWatch('joinStatus', form);

  const loadGroups = async (preferId?: string) => {
    const list = await adminApi.listSupportGroups();
    setGroups(list);
    const target = list.find((g) => g.id === preferId) ?? list[0];
    if (target) {
      setSelectedId(target.id);
      form.setFieldsValue(target);
    } else {
      setSelectedId('new');
      form.resetFields();
    }
  };

  useEffect(() => {
    void loadGroups();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const handleSelectGroup = (group: SupportGroupItem) => {
    setSelectedId(group.id);
    form.setFieldsValue(group);
  };

  const handleStartNew = () => {
    setSelectedId('new');
    form.setFieldsValue({
      name: '',
      tag: '官方售后',
      description: '',
      joinStatus: 'open',
      qrObjectKey: '',
      qrPublicUrl: '',
      sortOrder: (groups.length + 1) * 10,
      enabled: true,
    });
  };

  const handleSave = async (values: SupportGroupSavePayload) => {
    if (!values.qrPublicUrl) {
      notify.warning('请先上传售后微信群二维码图片');
      return;
    }
    setSaving(true);
    try {
      if (selectedId === 'new') {
        const created = await adminApi.createSupportGroup(values);
        notify.success('售后微信群已创建');
        await loadGroups(created.id);
      } else {
        const updated = await adminApi.updateSupportGroup(selectedId, values);
        notify.success('售后微信群配置已更新');
        await loadGroups(updated.id);
      }
    } finally {
      setSaving(false);
    }
  };

  const handleDelete = async (id: string) => {
    await adminApi.deleteSupportGroup(id);
    notify.success('已删除该微信群配置');
    await loadGroups();
  };

  const uploadProps: UploadProps = {
    name: 'file',
    multiple: false,
    showUploadList: false,
    accept: 'image/png,image/jpeg,image/webp',
    customRequest: async (options) => {
      const file = options.file as File;
      try {
        const result = await adminApi.uploadSupportGroupQr(file);
        form.setFieldsValue({
          qrObjectKey: result.objectKey,
          qrPublicUrl: result.publicUrl,
        });
        notify.success('二维码已上传至 OSS 长期目录');
        options.onSuccess?.(result);
      } catch (err) {
        options.onError?.(err as Error);
      }
    },
  };

  return (
    <PageContainer
      title="售后微信群配置与二维码动态替换"
      extra={[
        <Button key="new" type="primary" icon={<PlusOutlined />} onClick={handleStartNew}>
          新增微信群
        </Button>,
      ]}
    >
      <Row gutter={[16, 16]}>
        <Col xs={24} xl={13} style={{ minWidth: 0 }}>
          <ProCard title="群列表与属性配置" bordered style={{ overflow: 'hidden' }}>
            <List
              size="small"
              bordered
              dataSource={groups}
              style={{ marginBottom: 16 }}
              renderItem={(item) => (
                <List.Item
                  style={{
                    cursor: 'pointer',
                    background: selectedId === item.id ? '#e6f4ff' : undefined,
                  }}
                  onClick={() => handleSelectGroup(item)}
                  actions={[
                    <Popconfirm
                      key="del"
                      title="确认删除该售后群？"
                      onConfirm={(e) => {
                        e?.stopPropagation();
                        void handleDelete(item.id);
                      }}
                    >
                      <Button
                        type="link"
                        size="small"
                        danger
                        onClick={(e) => e.stopPropagation()}
                      >
                        删除
                      </Button>
                    </Popconfirm>,
                  ]}
                >
                  <Space wrap size={[8, 4]}>
                    <Badge status={item.joinStatus === 'open' ? 'success' : 'error'} />
                    <Typography.Text strong>{item.name}</Typography.Text>
                    {item.tag ? <Tag>{item.tag}</Tag> : null}
                    <Tag color={item.enabled ? 'blue' : 'default'}>
                      {item.enabled ? '已启用' : '已停用'}
                    </Tag>
                    <Typography.Text type="secondary" style={{ whiteSpace: 'nowrap' }}>
                      排序: {item.sortOrder}
                    </Typography.Text>
                  </Space>
                </List.Item>
              )}
            />

            <Form
              form={form}
              layout="vertical"
              onFinish={(vals) => void handleSave(vals)}
              initialValues={{
                joinStatus: 'open',
                sortOrder: 10,
                enabled: true,
              }}
            >
              <Form.Item
                name="name"
                label="群名称"
                rules={[{ required: true, message: '请输入群名称' }]}
              >
                <Input placeholder="例如：Ozon 卖家交流 1 群" />
              </Form.Item>
              <Row gutter={12}>
                <Col xs={24} sm={12}>
                  <Form.Item name="tag" label="分类标签">
                    <Input placeholder="例如：官方售后 / 活动通知" />
                  </Form.Item>
                </Col>
                <Col xs={24} sm={12}>
                  <Form.Item name="joinStatus" label="加群状态" rules={[{ required: true }]}>
                    <Select
                      options={[
                        { label: '开放加入 (open)', value: 'open' },
                        { label: '已满暂不可加 (full)', value: 'full' },
                      ]}
                    />
                  </Form.Item>
                </Col>
              </Row>
              <Form.Item name="description" label="简短说明">
                <Input placeholder="例如：兑换码核销、软件使用答疑" />
              </Form.Item>
              <Row gutter={12}>
                <Col xs={24} sm={12}>
                  <Form.Item name="sortOrder" label="排序权重" rules={[{ required: true }]}>
                    <InputNumber min={0} max={9999} style={{ width: '100%' }} />
                  </Form.Item>
                </Col>
                <Col xs={24} sm={12}>
                  <Form.Item name="enabled" label="启用状态" valuePropName="checked">
                    <Switch checkedChildren="启用" unCheckedChildren="停用" />
                  </Form.Item>
                </Col>
              </Row>
              <Form.Item name="qrObjectKey" label="OSS 长期对象路径（assets/wechat-groups/...）">
                <Input readOnly placeholder="上传二维码后自动填充" />
              </Form.Item>
              <Form.Item name="qrPublicUrl" hidden>
                <Input />
              </Form.Item>
              <Button type="primary" htmlType="submit" loading={saving}>
                {selectedId === 'new' ? '创建售后群配置' : '保存当前群配置'}
              </Button>
            </Form>
          </ProCard>
        </Col>

        <Col xs={24} xl={11} style={{ minWidth: 0 }}>
          <Card
            title="拖拽上传二维码（OSS 长期目录）与实时预览"
            style={{ width: '100%', overflow: 'hidden' }}
            styles={{
              header: { whiteSpace: 'normal', wordBreak: 'break-word' },
              body: { padding: 16 },
            }}
          >
            <Upload.Dragger {...uploadProps} style={{ marginBottom: 16 }}>
              <p className="ant-upload-drag-icon">
                <InboxOutlined />
              </p>
              <p className="ant-upload-text">点击或拖拽微信群二维码图片到此区域</p>
              <p className="ant-upload-hint">
                自动写入阿里云 OSS 长期目录 assets/wechat-groups/，不受 7 天自动清理策略影响
              </p>
            </Upload.Dragger>

            <Card
              title="桌面端侧边栏 & 弹窗效果预览"
              size="small"
              style={{ width: '100%', maxWidth: '100%', overflow: 'hidden' }}
              styles={{
                header: { whiteSpace: 'normal', wordBreak: 'break-word' },
                body: { padding: 12 },
              }}
            >
              <div
                style={{
                  display: 'flex',
                  flexDirection: 'column',
                  alignItems: 'center',
                  gap: 8,
                  width: '100%',
                  textAlign: 'center',
                }}
              >
                <Space wrap size="small" style={{ justifyContent: 'center' }}>
                  <Badge status={previewStatus === 'open' ? 'success' : 'error'} />
                  <Typography.Text strong>{previewName || '未命名售后群'}</Typography.Text>
                  {previewTag ? <Tag color="blue">{previewTag}</Tag> : null}
                </Space>
                <Typography.Text type="secondary" style={{ wordBreak: 'break-word' }}>
                  {previewDesc || '扫码加入官方售后交流群'}
                </Typography.Text>
                {qrPublicUrl ? (
                  <Image
                    src={qrPublicUrl}
                    alt="售后微信群二维码预览"
                    width={168}
                    height={168}
                    style={{
                      maxWidth: '100%',
                      objectFit: 'contain',
                      borderRadius: 8,
                      border: '1px solid #f0f0f0',
                    }}
                  />
                ) : (
                  <div
                    style={{
                      width: 168,
                      maxWidth: '100%',
                      height: 168,
                      display: 'flex',
                      alignItems: 'center',
                      justifyContent: 'center',
                      background: '#fafafa',
                      border: '1px dashed #d9d9d9',
                      borderRadius: 8,
                    }}
                  >
                    <Typography.Text type="secondary">待上传二维码</Typography.Text>
                  </div>
                )}
              </div>
            </Card>
          </Card>
        </Col>
      </Row>
    </PageContainer>
  );
};
