import { PlusOutlined } from '@ant-design/icons';
import type { ActionType, ProColumns } from '@ant-design/pro-components';
import { PageContainer, ProTable } from '@ant-design/pro-components';
import { App, Button, Image, Space, Tag, Typography, Upload } from 'antd';
import React, { useRef, useState } from 'react';
import {
  deleteAudioReviewSession,
  listAudioReviewSessions,
  regenerateAudioReviewToken,
  uploadAudioReviewCover,
} from '@/services/youwumeng/audioReview';
import { formatDateTime } from '@/services/youwumeng/format';
import type { AudioReviewSession } from '@/services/youwumeng/typings';
import CreateSessionModal from './create-modal';
import ItemsDrawer from './items-drawer';

const EventAudioReview: React.FC = () => {
  const { message, modal } = App.useApp();
  const actionRef = useRef<ActionType>(null);
  const [createOpen, setCreateOpen] = useState(false);
  const [active, setActive] = useState<AudioReviewSession | null>(null);
  const [coverUploadingId, setCoverUploadingId] = useState<number | null>(null);

  const handleCoverUpload = async (record: AudioReviewSession, file: File) => {
    if (!/\.(jpe?g|png)$/i.test(file.name)) {
      message.error('仅支持 png/jpg 图片');
      return;
    }
    if (file.size > 2 * 1024 * 1024) {
      message.error('图片不能超过 2MB');
      return;
    }
    setCoverUploadingId(record.id);
    try {
      await uploadAudioReviewCover(record.id, file);
      message.success('封面已更新');
      actionRef.current?.reload();
    } catch (err) {
      message.error(
        err instanceof Error ? err.message : '封面更新失败，请稍后重试',
      );
    } finally {
      setCoverUploadingId(null);
    }
  };

  const handleRegenerate = (record: AudioReviewSession) => {
    modal.confirm({
      title: '重新生成试听链接？',
      content: '旧链接将立即失效，已发出的链接需要重新分发。',
      okText: '重新生成',
      cancelText: '取消',
      onOk: async () => {
        try {
          const next = await regenerateAudioReviewToken(record.id);
          message.success(`新链接：${next.link}`);
          actionRef.current?.reload();
        } catch (err) {
          message.error(
            err instanceof Error ? err.message : '重新生成失败，请稍后重试',
          );
        }
      },
    });
  };

  const handleDelete = (record: AudioReviewSession) => {
    modal.confirm({
      title: '删除整个音频核对批次？',
      content: '批次下所有音频文件与条目会一并删除，且无法恢复。',
      okText: '删除',
      okButtonProps: { danger: true },
      cancelText: '取消',
      onOk: async () => {
        try {
          await deleteAudioReviewSession(record.id);
          message.success('已删除');
          actionRef.current?.reload();
        } catch (err) {
          message.error(
            err instanceof Error ? err.message : '删除失败，请稍后重试',
          );
        }
      },
    });
  };

  const columns: ProColumns<AudioReviewSession>[] = [
    {
      title: '批次',
      dataIndex: 'title',
      width: 260,
      render: (_, record) => (
        <div>
          <Typography.Text strong>{record.title}</Typography.Text>
          <div>
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              {record.event_id ? `赛事 ID ${record.event_id}` : '未关联赛事'}
            </Typography.Text>
          </div>
        </div>
      ),
    },
    {
      title: '试听链接',
      dataIndex: 'link',
      width: 320,
      render: (_, record) => (
        <div>
          <Typography.Text
            copyable={{ text: record.link }}
            ellipsis
            style={{ maxWidth: 280 }}
          >
            {record.link}
          </Typography.Text>
          <div>
            <Typography.Link
              href={record.link}
              target="_blank"
              rel="noreferrer"
              style={{ fontSize: 12 }}
            >
              打开链接
            </Typography.Link>
          </div>
        </div>
      ),
    },
    {
      title: '封面图',
      dataIndex: 'cover_image_url',
      width: 130,
      render: (_, record) => (
        <div>
          <Image
            src={record.cover_image_url || '/cover.jpg'}
            alt="批次封面图"
            width={88}
            height={50}
            style={{ objectFit: 'cover', borderRadius: 4 }}
          />
          <div>
            <Upload
              accept=".jpg,.jpeg,.png"
              showUploadList={false}
              beforeUpload={(file) => {
                void handleCoverUpload(record, file);
                return Upload.LIST_IGNORE;
              }}
            >
              <Typography.Link disabled={coverUploadingId === record.id}>
                {coverUploadingId === record.id ? '上传中...' : '更换图片'}
              </Typography.Link>
            </Upload>
          </div>
        </div>
      ),
    },
    {
      title: '音频数',
      dataIndex: 'item_count',
      width: 100,
      render: (_, record) =>
        record.item_count > 0 ? (
          <Tag color="blue">{record.item_count} 首</Tag>
        ) : (
          <Tag>暂无音频</Tag>
        ),
    },
    {
      title: '更新时间',
      dataIndex: 'updated_at',
      width: 160,
      render: (_, record) => formatDateTime(record.updated_at),
    },
    {
      title: '操作',
      valueType: 'option',
      width: 200,
      render: (_, record) => (
        <Space wrap size={4}>
          <Typography.Link onClick={() => setActive(record)}>
            管理音频
          </Typography.Link>
          <Typography.Link onClick={() => handleRegenerate(record)}>
            重新生成链接
          </Typography.Link>
          <Typography.Link
            style={{ color: '#ff4d4f' }}
            onClick={() => handleDelete(record)}
          >
            删除
          </Typography.Link>
        </Space>
      ),
    },
  ];

  return (
    <PageContainer title={false}>
      <ProTable<AudioReviewSession>
        headerTitle="音频核对"
        rowKey="id"
        actionRef={actionRef}
        columns={columns}
        search={false}
        pagination={false}
        request={async () => {
          const data = await listAudioReviewSessions();
          return { data: data.list, total: data.list.length, success: true };
        }}
        toolBarRender={() => [
          <Button
            key="create"
            type="primary"
            icon={<PlusOutlined />}
            onClick={() => setCreateOpen(true)}
          >
            新建批次
          </Button>,
        ]}
      />

      <CreateSessionModal
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        onSuccess={(created) => {
          setCreateOpen(false);
          actionRef.current?.reload();
          message.success(`批次已创建：${created.link}`);
          setActive(created);
        }}
      />

      <ItemsDrawer
        session={active}
        open={Boolean(active)}
        onClose={() => setActive(null)}
        onChanged={() => actionRef.current?.reload()}
      />
    </PageContainer>
  );
};

export default EventAudioReview;
