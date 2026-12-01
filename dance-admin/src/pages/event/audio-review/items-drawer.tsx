import { InboxOutlined, ReloadOutlined } from '@ant-design/icons';
import type { TableColumnsType, UploadProps } from 'antd';
import {
  Alert,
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
import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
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
import { naturalCompare } from '@/utils/natural-sort';
import EditItemModal from './edit-item-modal';

const { Dragger } = Upload;

const MAX_AUDIO_BYTES = 100 * 1024 * 1024;

type UploadStatus = 'pending' | 'uploading' | 'success' | 'error';

interface UploadTask {
  uid: string;
  sessionId: number;
  key: string;
  file: File;
  status: UploadStatus;
  error?: string;
}

const STATUS_META: Record<UploadStatus, { color: string; text: string }> = {
  pending: { color: 'default', text: '等待上传' },
  uploading: { color: 'processing', text: '上传中' },
  success: { color: 'success', text: '已完成' },
  error: { color: 'error', text: '失败' },
};

/** 重复文件判定键：同一批次内同 名称/大小/修改时间 视为同一文件。 */
function fileKey(sessionId: number, file: File): string {
  return `${sessionId}|${file.name}|${file.size}|${file.lastModified}`;
}

function isMp3(file: { name: string; size: number }): boolean {
  return /\.mp3$/i.test(file.name) && file.size <= MAX_AUDIO_BYTES;
}

function formatSize(bytes: number): string {
  if (bytes >= 1024 * 1024) {
    return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
  }
  return `${Math.max(1, Math.round(bytes / 1024))} KB`;
}

interface ItemsDrawerProps {
  session: AudioReviewSession | null;
  open: boolean;
  onClose: () => void;
  onChanged?: () => void;
}

/**
 * 批次音频管理抽屉：拖拽/多选 mp3 后进入受控上传队列，按文件名顺序逐个上传，
 * 全部结束后统一刷新列表，避免并发上传导致的列表缺失与重复。
 */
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
  const [tasks, setTasks] = useState<UploadTask[]>([]);

  const tasksRef = useRef<UploadTask[]>([]);
  const queueRef = useRef<UploadTask[]>([]);
  const processingRef = useRef(false);
  const uidRef = useRef(0);
  const sessionRef = useRef(session);

  useEffect(() => {
    tasksRef.current = tasks;
  }, [tasks]);

  useEffect(() => {
    sessionRef.current = session;
  }, [session]);

  const reload = useCallback(async () => {
    const current = sessionRef.current;
    if (!current) {
      return;
    }
    setLoading(true);
    try {
      const data = await getAudioReviewSession(current.id);
      // 上传过程中切换批次时，丢弃过期响应，避免覆盖新批次数据。
      if (sessionRef.current?.id !== current.id) {
        return;
      }
      setDetail(data);
    } catch (err) {
      message.error(err instanceof Error ? err.message : '加载音频条目失败');
    } finally {
      if (sessionRef.current?.id === current.id) {
        setLoading(false);
      }
    }
  }, [message]);

  useEffect(() => {
    if (open && session) {
      void reload();
    }
    if (!open) {
      setDetail(null);
      setSelectedKeys([]);
      queueRef.current = [];
      tasksRef.current = [];
      setTasks([]);
    }
  }, [open, session, reload]);

  const updateTask = useCallback((uid: string, patch: Partial<UploadTask>) => {
    setTasks((prev) =>
      prev.map((task) => (task.uid === uid ? { ...task, ...patch } : task)),
    );
  }, []);

  // pump 按队列顺序逐个上传；任务自带 sessionId，切换批次也不会传错。
  const pump = useCallback(async () => {
    if (processingRef.current) {
      return;
    }
    processingRef.current = true;
    let uploadedAny = false;
    try {
      for (;;) {
        const task = queueRef.current.shift();
        if (!task) {
          break;
        }
        updateTask(task.uid, { status: 'uploading', error: undefined });
        try {
          await uploadAudioReviewItem(task.sessionId, task.file);
          updateTask(task.uid, { status: 'success' });
          uploadedAny = true;
        } catch (err) {
          updateTask(task.uid, {
            status: 'error',
            error: err instanceof Error ? err.message : '上传失败',
          });
        }
      }
    } finally {
      processingRef.current = false;
    }
    // 整批结束后只刷新一次，避免并发 reload 相互覆盖造成「文件缺失」。
    if (uploadedAny) {
      await reload();
      onChanged?.();
    }
  }, [reload, onChanged, updateTask]);

  const enqueueFiles = useCallback(
    (files: File[]) => {
      if (!session || files.length === 0) {
        return;
      }
      const existing = new Set(
        tasksRef.current
          .filter((task) => task.status !== 'error')
          .map((task) => task.key),
      );
      const accepted: UploadTask[] = [];
      let duplicates = 0;
      for (const file of files) {
        const key = fileKey(session.id, file);
        if (existing.has(key)) {
          duplicates += 1;
          continue;
        }
        existing.add(key);
        uidRef.current += 1;
        accepted.push({
          uid: `task-${uidRef.current}`,
          sessionId: session.id,
          key,
          file,
          status: 'pending',
        });
      }
      if (duplicates > 0) {
        message.warning(`已跳过 ${duplicates} 个重复文件`);
      }
      if (accepted.length === 0) {
        return;
      }
      // 入队前按文件名自然排序，保证上传顺序与列表顺序一致。
      accepted.sort((a, b) => naturalCompare(a.file.name, b.file.name));
      setTasks((prev) => [...prev, ...accepted]);
      queueRef.current.push(...accepted);
      void pump();
    },
    [session, message, pump],
  );

  const handleBeforeUpload: UploadProps['beforeUpload'] = (file, fileList) => {
    // 选择/拖拽是一个批次：在最后一份文件回调时统一校验、提示并入队。
    if (file === fileList[fileList.length - 1]) {
      const rejected = fileList.filter((item) => !isMp3(item));
      if (rejected.length > 0) {
        const names = rejected
          .slice(0, 5)
          .map((item) => item.name)
          .join('、');
        message.error(
          `仅支持 mp3 格式（≤100MB），已跳过 ${rejected.length} 个文件：${names}${rejected.length > 5 ? ' 等' : ''}`,
        );
      }
      const accepted = fileList.filter((item) => isMp3(item));
      if (accepted.length > 0) {
        enqueueFiles(accepted);
      }
    }
    // 阻止 antd 自动上传，由受控队列接管。
    return Upload.LIST_IGNORE;
  };

  const retryTasks = (list: UploadTask[]) => {
    if (list.length === 0) {
      return;
    }
    const uids = new Set(list.map((task) => task.uid));
    setTasks((prev) =>
      prev.map((task) =>
        uids.has(task.uid)
          ? { ...task, status: 'pending', error: undefined }
          : task,
      ),
    );
    queueRef.current.push(
      ...list.map((task) => ({ ...task, status: 'pending' as const })),
    );
    void pump();
  };

  const clearTasks = () => {
    queueRef.current = [];
    tasksRef.current = [];
    setTasks([]);
  };

  const stats = useMemo(() => {
    const result = { pending: 0, uploading: 0, success: 0, error: 0 };
    for (const task of tasks) {
      result[task.status] += 1;
    }
    return result;
  }, [tasks]);

  const failedTasks = useMemo(
    () => tasks.filter((task) => task.status === 'error'),
    [tasks],
  );

  const sortedTasks = useMemo(
    () =>
      [...tasks].sort((a, b) => naturalCompare(a.file.name, b.file.name)),
    [tasks],
  );

  const tableData = useMemo(() => {
    const items = detail?.items ?? [];
    return [...items].sort((a, b) =>
      naturalCompare(
        a.original_filename || a.player_name,
        b.original_filename || b.player_name,
      ),
    );
  }, [detail]);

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
    {
      title: '原文件名',
      dataIndex: 'original_filename',
      ellipsis: true,
      render: (_, record) => (
        <Typography.Text ellipsis style={{ maxWidth: 220 }}>
          {record.original_filename}
        </Typography.Text>
      ),
    },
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

  const uploading = stats.uploading > 0;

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
        beforeUpload={handleBeforeUpload}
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

      <Alert
        type="info"
        showIcon
        style={{ marginTop: 12 }}
        message="仅支持 mp3 格式（单个不超过 100MB）。wav、m4a 等其他格式会提示并拒绝上传。"
      />

      {tasks.length > 0 && (
        <div style={{ marginTop: 16 }}>
          <div
            style={{
              display: 'flex',
              justifyContent: 'space-between',
              alignItems: 'center',
              gap: 12,
              flexWrap: 'wrap',
              marginBottom: 8,
            }}
          >
            <Space size={6} wrap>
              <Typography.Text strong>共 {tasks.length} 个</Typography.Text>
              {stats.uploading > 0 && (
                <Tag color="processing">上传中 {stats.uploading}</Tag>
              )}
              {stats.pending > 0 && <Tag>等待 {stats.pending}</Tag>}
              {stats.success > 0 && (
                <Tag color="success">成功 {stats.success}</Tag>
              )}
              {stats.error > 0 && <Tag color="error">失败 {stats.error}</Tag>}
            </Space>
            <Space>
              <Button
                size="small"
                disabled={failedTasks.length === 0}
                onClick={() => retryTasks(failedTasks)}
              >
                重试失败
              </Button>
              <Button size="small" disabled={uploading} onClick={clearTasks}>
                清除列表
              </Button>
            </Space>
          </div>
          <div
            style={{
              maxHeight: 180,
              overflowY: 'auto',
              border: '1px solid #f0f0f0',
              borderRadius: 8,
              padding: '2px 12px',
            }}
          >
            {sortedTasks.map((task) => (
              <div
                key={task.uid}
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  gap: 8,
                  padding: '6px 0',
                  borderBottom: '1px solid #fafafa',
                }}
              >
                <Typography.Text
                  ellipsis
                  style={{ flex: 1, minWidth: 0 }}
                  title={task.file.name}
                >
                  {task.file.name}
                </Typography.Text>
                <Typography.Text
                  type="secondary"
                  style={{ fontSize: 12, flex: 'none' }}
                >
                  {formatSize(task.file.size)}
                </Typography.Text>
                <Tag
                  color={STATUS_META[task.status].color}
                  style={{ marginInlineEnd: 0, flex: 'none' }}
                >
                  {STATUS_META[task.status].text}
                </Tag>
                {task.status === 'error' && (
                  <Button
                    type="link"
                    size="small"
                    style={{ paddingInline: 0, flex: 'none' }}
                    onClick={() => retryTasks([task])}
                  >
                    重试
                  </Button>
                )}
              </div>
            ))}
          </div>
          {(stats.pending > 0 || uploading) && (
            <Typography.Text
              type="secondary"
              style={{ fontSize: 12, display: 'block', marginTop: 8 }}
            >
              正在按文件名顺序逐个上传，全部完成后自动刷新列表。
            </Typography.Text>
          )}
        </div>
      )}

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
        dataSource={tableData}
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
