import { InboxOutlined, ReloadOutlined } from '@ant-design/icons';
import type { TableColumnsType, UploadProps } from 'antd';
import {
  App,
  Button,
  Drawer,
  Popconfirm,
  Space,
  Table,
  Tag,
  Typography,
  Upload,
} from 'antd';
import React, { useCallback, useEffect, useState } from 'react';
import {
  deleteAudioReviewItem,
  deleteAudioReviewItems,
  getAudioReviewSession,
  uploadAudioReviewItem,
} from '@/services/youwumeng/audioReview';
import type {
  AudioReviewItem,
  AudioReviewSession,
  AudioReviewSessionDetail,
} from '@/services/youwumeng/typings';
import EditItemModal from './edit-item-modal';

const { Dragger } = Upload;

const MAX_AUDIO_BYTES = 100 * 1024 * 1024;

interface ItemsDrawerProps {
  session: AudioReviewSession | null;
  open: boolean;
  onClose: () => void;
  onChanged?: () => void;
}

/** 批次音频管理抽屉：拖拽批量上传 mp3、试听、修正字段、删除。 */
const ItemsDrawer: React.FC<ItemsDrawerProps> = ({
  session,
  open,
  onClose,
  onChanged,
}) => {
  const { message, modal } = App.useApp();
  const [detail, setDetail] = useState<AudioReviewSessionDetail | null>(null);
  const [loading, setLoading] = useState(false);
  const [editItem, setEditItem] = useState<AudioReviewItem | null>(null);
  const [selectedKeys, setSelectedKeys] = useState<React.Key[]>([]);

  const reload = useCallback(async () => {
    if (!session) {
      return;
    }
    setLoading(true);
    try {
      setDetail(await getAudioReviewSession(session.id));
    } catch (err) {
      message.error(err instanceof Error ? err.message : '加载音频条目失败');
    } finally {
      setLoading(false);
    }
  }, [session, message]);

  useEffect(() => {
    if (open && session) {
      void reload();
    }
    if (!open) {
      setDetail(null);
      setSelectedKeys([]);
    }
  }, [open, session, reload]);

  const beforeUpload: UploadProps['beforeUpload'] = (file) => {
    if (!/\.mp3$/i.test(file.name)) {
      message.error(`${file.name}：仅支持 mp3 格式`);
      return Upload.LIST_IGNORE;
    }
    if (file.size > MAX_AUDIO_BYTES) {
      message.error(`${file.name}：音频不能超过 100MB`);
      return Upload.LIST_IGNORE;
    }
    return true;
  };

  const handleUpload: UploadProps['customRequest'] = async ({
    file,
    onSuccess,
    onError,
  }) => {
    if (!session) {
      return;
    }
    try {
      await uploadAudioReviewItem(session.id, file as File);
      onSuccess?.({});
      void reload();
      onChanged?.();
    } catch (err) {
      onError?.(err as Error);
      message.error(
        `${(file as File).name}：${err instanceof Error ? err.message : '上传失败'}`,
      );
    }
  };

  const handleDelete = async (item: AudioReviewItem) => {
    if (!session) {
      return;
    }
    try {
      await deleteAudioReviewItem(session.id, item.id);
      message.success('已删除');
      void reload();
      onChanged?.();
    } catch (err) {
      message.error(
        err instanceof Error ? err.message : '删除失败，请稍后重试',
      );
    }
  };

  const handleBatchDelete = () => {
    if (!session || selectedKeys.length === 0) {
      return;
    }
    const ids = selectedKeys.map(Number);
    modal.confirm({
      title: `删除选中的 ${ids.length} 条音频？`,
      content: '音频文件会一并删除，且无法恢复。',
      okText: '删除',
      okButtonProps: { danger: true },
      cancelText: '取消',
      onOk: async () => {
        try {
          await deleteAudioReviewItems(session.id, ids);
          message.success(`已删除 ${ids.length} 条`);
          setSelectedKeys([]);
          void reload();
          onChanged?.();
        } catch (err) {
          message.error(
            err instanceof Error ? err.message : '批量删除失败，请稍后重试',
          );
        }
      },
    });
  };

  const columns: TableColumnsType<AudioReviewItem> = [
    { title: '组别', dataIndex: 'group_name', width: 76 },
    { title: '编号', dataIndex: 'entry_no', width: 76 },
    {
      title: '姓名',
      dataIndex: 'player_name',
      width: 120,
      render: (_, record) => (
        <Space size={4}>
          <span>{record.player_name || '—'}</span>
          {!record.group_name && !record.entry_no && !record.program_name && (
            <Tag color="warning">待修正</Tag>
          )}
        </Space>
      ),
    },
    { title: '节目名', dataIndex: 'program_name', width: 120, ellipsis: true },
    { title: '原文件名', dataIndex: 'original_filename', ellipsis: true },
    {
      title: '试听',
      dataIndex: 'audio_url',
      width: 240,
      render: (_, record) => (
        // biome-ignore lint/a11y/useMediaCaption: 舞蹈音频为纯音乐，无字幕轨
        <audio
          controls
          preload="none"
          src={record.audio_url}
          style={{ width: 216 }}
        />
      ),
    },
    {
      title: '操作',
      width: 110,
      render: (_, record) => (
        <Space size={4}>
          <Typography.Link onClick={() => setEditItem(record)}>
            编辑
          </Typography.Link>
          <Popconfirm
            title="删除这条音频？"
            okText="删除"
            cancelText="取消"
            onConfirm={() => void handleDelete(record)}
          >
            <Typography.Link style={{ color: '#ff4d4f' }}>删除</Typography.Link>
          </Popconfirm>
        </Space>
      ),
    },
  ];

  return (
    <Drawer
      title={session ? `${session.title} · 音频条目` : '音频条目'}
      open={open}
      size={960}
      onClose={onClose}
      extra={
        <Button icon={<ReloadOutlined />} onClick={() => void reload()}>
          刷新
        </Button>
      }
    >
      <Dragger
        multiple
        accept=".mp3,audio/mpeg"
        showUploadList={false}
        beforeUpload={beforeUpload}
        customRequest={handleUpload}
      >
        <p className="ant-upload-drag-icon">
          <InboxOutlined />
        </p>
        <p className="ant-upload-text">点击或拖拽多个 mp3 到这里批量上传</p>
        <p className="ant-upload-hint">
          文件名建议：组别-编号-姓名-节目名.mp3，如
          U11-A5-刘子涵-《卜卦》.mp3；不符合格式时会整段作为姓名，可在列表中修正。
        </p>
      </Dragger>

      <div
        style={{
          display: 'flex',
          justifyContent: 'space-between',
          alignItems: 'center',
          margin: '16px 0 8px',
        }}
      >
        <Typography.Text type="secondary">
          {selectedKeys.length > 0
            ? `已选 ${selectedKeys.length} 条`
            : `共 ${detail?.items.length ?? 0} 条音频`}
        </Typography.Text>
        <Button
          danger
          disabled={selectedKeys.length === 0}
          onClick={handleBatchDelete}
        >
          批量删除
        </Button>
      </div>

      <Table<AudioReviewItem>
        rowKey="id"
        size="small"
        loading={loading}
        columns={columns}
        dataSource={detail?.items ?? []}
        rowSelection={{
          selectedRowKeys: selectedKeys,
          preserveSelectedRowKeys: true,
          onChange: (keys) => setSelectedKeys(keys),
        }}
        pagination={{ pageSize: 20, showSizeChanger: true }}
        locale={{ emptyText: '暂无音频，先上传一批 mp3' }}
      />

      <EditItemModal
        sessionId={session?.id ?? null}
        item={editItem}
        open={Boolean(editItem)}
        onClose={() => setEditItem(null)}
        onSuccess={() => {
          setEditItem(null);
          void reload();
          onChanged?.();
        }}
      />
    </Drawer>
  );
};

export default ItemsDrawer;
