import { App, Form, Input, InputNumber, Modal } from 'antd';
import React, { useState } from 'react';
import { createAudioReviewSession } from '@/services/youwumeng/audioReview';
import type { AudioReviewSession } from '@/services/youwumeng/typings';

interface CreateSessionModalProps {
  open: boolean;
  onClose: () => void;
  onSuccess: (session: AudioReviewSession) => void;
}

interface FormValues {
  title: string;
  event_id?: number | null;
}

/** 新建音频核对批次：批次名称必填，赛事可选。 */
const CreateSessionModal: React.FC<CreateSessionModalProps> = ({
  open,
  onClose,
  onSuccess,
}) => {
  const { message } = App.useApp();
  const [form] = Form.useForm<FormValues>();
  const [submitting, setSubmitting] = useState(false);

  const handleOk = async () => {
    let values: FormValues;
    try {
      values = await form.validateFields();
    } catch {
      return;
    }
    setSubmitting(true);
    try {
      const created = await createAudioReviewSession({
        title: values.title.trim(),
        event_id: values.event_id ?? null,
      });
      form.resetFields();
      onSuccess(created);
    } catch (err) {
      message.error(
        err instanceof Error ? err.message : '创建失败，请稍后重试',
      );
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title="新建音频核对批次"
      open={open}
      confirmLoading={submitting}
      destroyOnHidden
      onOk={() => void handleOk()}
      onCancel={() => {
        form.resetFields();
        onClose();
      }}
    >
      <Form form={form} layout="vertical" preserve={false}>
        <Form.Item
          name="title"
          label="批次名称"
          rules={[{ required: true, message: '请填写批次名称' }]}
        >
          <Input maxLength={100} placeholder="如：2026 秋季赛音频核对" />
        </Form.Item>
        <Form.Item
          name="event_id"
          label="关联赛事 ID（可选）"
          extra="不关联赛事时留空即可"
        >
          <InputNumber
            min={1}
            style={{ width: '100%' }}
            placeholder="留空表示不关联赛事"
          />
        </Form.Item>
      </Form>
    </Modal>
  );
};

export default CreateSessionModal;
