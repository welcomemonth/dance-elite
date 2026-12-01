import { App, Form, Input, Modal } from 'antd';
import React, { useEffect, useState } from 'react';
import { updateAudioReviewItem } from '@/services/youwumeng/audioReview';
import type { AudioReviewItem } from '@/services/youwumeng/typings';

interface EditItemModalProps {
  sessionId: number | null;
  item: AudioReviewItem | null;
  open: boolean;
  onClose: () => void;
  onSuccess: () => void;
}

interface FormValues {
  group_name?: string;
  entry_no?: string;
  player_name?: string;
  program_name?: string;
}

/** 修正条目字段（文件名解析失败或需要调整展示时使用）。 */
const EditItemModal: React.FC<EditItemModalProps> = ({
  sessionId,
  item,
  open,
  onClose,
  onSuccess,
}) => {
  const { message } = App.useApp();
  const [form] = Form.useForm<FormValues>();
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (open && item) {
      form.setFieldsValue({
        group_name: item.group_name,
        entry_no: item.entry_no,
        player_name: item.player_name,
        program_name: item.program_name,
      });
    }
  }, [form, item, open]);

  const handleOk = async () => {
    if (!sessionId || !item) {
      return;
    }
    let values: FormValues;
    try {
      values = await form.validateFields();
    } catch {
      return;
    }
    setSubmitting(true);
    try {
      await updateAudioReviewItem(sessionId, item.id, {
        group_name: values.group_name ?? '',
        entry_no: values.entry_no ?? '',
        player_name: values.player_name ?? '',
        program_name: values.program_name ?? '',
      });
      message.success('已保存');
      onSuccess();
    } catch (err) {
      message.error(
        err instanceof Error ? err.message : '保存失败，请稍后重试',
      );
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title="编辑音频条目"
      open={open}
      confirmLoading={submitting}
      destroyOnHidden
      onOk={() => void handleOk()}
      onCancel={onClose}
    >
      <Form form={form} layout="vertical" preserve={false}>
        <Form.Item name="group_name" label="组别">
          <Input placeholder="如 U11" />
        </Form.Item>
        <Form.Item name="entry_no" label="编号">
          <Input placeholder="如 A5" />
        </Form.Item>
        <Form.Item name="player_name" label="选手姓名">
          <Input />
        </Form.Item>
        <Form.Item name="program_name" label="节目名">
          <Input />
        </Form.Item>
        <p style={{ margin: 0, fontSize: 12, color: '#999' }}>
          列表按原文件名自然排序（U11-A1 → U11-A2 → U13-B1）。
        </p>
      </Form>
    </Modal>
  );
};

export default EditItemModal;
