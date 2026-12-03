import { Alert, App, DatePicker, Descriptions, Form, Input, InputNumber, Modal, Table, Typography } from 'antd';
import type { Dayjs } from 'dayjs';
import dayjs from 'dayjs';
import React, { useEffect, useState } from 'react';
import { getLotterySession, updateLotterySession } from '@/services/youwumeng/lottery';
import type { LotteryGroupStat, LotterySessionDetail } from '@/services/youwumeng/typings';

interface SettingsFormValues {
  start_at?: Dayjs;
  end_at?: Dayjs;
  remind_before_minutes?: number;
  sms_remind_template?: string;
  sms_result_template?: string;
  share_desc?: string;
  share_image?: string;
  competition_time?: string;
  competition_venue?: string;
}

/** 「抽签设置」弹窗：维护时间窗口/短信模板，并展示分组进度。 */
const SettingsLotteryModal: React.FC<{
  token: string | null;
  open: boolean;
  onClose: () => void;
  onSuccess: () => void;
}> = ({ token, open, onClose, onSuccess }) => {
  const { message } = App.useApp();
  const [form] = Form.useForm<SettingsFormValues>();
  const [detail, setDetail] = useState<LotterySessionDetail | null>(null);
  const [loading, setLoading] = useState(false);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (!open || !token) return;
    setLoading(true);
    getLotterySession(token)
      .then((data) => {
        setDetail(data);
        form.setFieldsValue({
          start_at: data.start_at ? dayjs(data.start_at) : undefined,
          end_at: data.end_at ? dayjs(data.end_at) : undefined,
          remind_before_minutes: data.remind_before_minutes || 120,
          sms_remind_template: data.sms_remind_template,
          sms_result_template: data.sms_result_template,
          share_desc: data.share_desc,
          share_image: data.share_image,
          competition_time: data.competition_time,
          competition_venue: data.competition_venue,
        });
      })
      .catch((err) => message.error(err instanceof Error ? err.message : '加载失败'))
      .finally(() => setLoading(false));
  }, [open, token, form, message]);

  const close = () => {
    setDetail(null);
    form.resetFields();
    onClose();
  };

  const handleSubmit = async () => {
    if (!token) return;
    const values = await form.validateFields();
    setSubmitting(true);
    try {
      await updateLotterySession(token, {
        start_at: values.start_at?.format('YYYY-MM-DD HH:mm') ?? '',
        end_at: values.end_at?.format('YYYY-MM-DD HH:mm') ?? '',
        remind_before_minutes: values.remind_before_minutes ?? 120,
        sms_remind_template: values.sms_remind_template ?? '',
        sms_result_template: values.sms_result_template ?? '',
        share_desc: values.share_desc ?? '',
        share_image: values.share_image ?? '',
        competition_time: values.competition_time ?? '',
        competition_venue: values.competition_venue ?? '',
      });
      message.success('抽签设置已保存');
      onSuccess();
      close();
    } catch (err) {
      message.error(err instanceof Error ? err.message : '保存失败，请稍后重试');
    } finally {
      setSubmitting(false);
    }
  };

  const groupColumns = [
    { title: '舞种', dataIndex: 'genre_label', width: 120 },
    { title: '年龄组', dataIndex: 'age_group', width: 90 },
    { title: '分组', dataIndex: 'letter', width: 80, render: (letter: string) => `${letter} 组` },
    { title: '人数', dataIndex: 'size', width: 80 },
    {
      title: '已抽',
      dataIndex: 'drawn',
      width: 80,
      render: (_: number, record: LotteryGroupStat) => `${record.drawn}/${record.size}`,
    },
  ];

  return (
    <Modal
      title="抽签设置"
      open={open}
      onCancel={close}
      onOk={handleSubmit}
      okText="保存"
      confirmLoading={submitting}
      loading={loading}
      width={720}
      destroyOnHidden
    >
      {detail && (
        <>
          <Descriptions column={1} size="small" style={{ marginBottom: 16 }}>
            <Descriptions.Item label="赛事">{detail.event_name}</Descriptions.Item>
            <Descriptions.Item label="抽签链接">
              <Typography.Text copyable={{ text: detail.link }}>
                {detail.link}
              </Typography.Text>
            </Descriptions.Item>
            <Descriptions.Item label="进度">
              已抽 {detail.drawn_count} / 共 {detail.player_count} 人
              {detail.pending_count > 0 ? `（未抽 ${detail.pending_count} 人）` : ''}
            </Descriptions.Item>
          </Descriptions>

          <Form form={form} layout="vertical">
            <Form.Item name="start_at" label="抽签开始时间（留空表示不限制）">
              <DatePicker showTime format="YYYY-MM-DD HH:mm" style={{ width: '100%' }} />
            </Form.Item>
            <Form.Item
              name="end_at"
              label="抽签截止时间（到点后未抽选手由系统自动分配）"
              dependencies={['start_at']}
              rules={[
                ({ getFieldValue }) => ({
                  validator(_, value: Dayjs | undefined) {
                    const start = getFieldValue('start_at') as Dayjs | undefined;
                    if (!value || !start || start.isBefore(value)) {
                      return Promise.resolve();
                    }
                    return Promise.reject(new Error('截止时间必须晚于开始时间'));
                  },
                }),
              ]}
            >
              <DatePicker showTime format="YYYY-MM-DD HH:mm" style={{ width: '100%' }} />
            </Form.Item>
            <Form.Item name="remind_before_minutes" label="截止前提醒短信（分钟）">
              <InputNumber min={0} max={10080} style={{ width: '100%' }} />
            </Form.Item>
            <Form.Item name="sms_remind_template" label="提醒短信模板 CODE">
              <Input placeholder="留空则不发提醒短信" />
            </Form.Item>
            <Form.Item name="sms_result_template" label="结果短信模板 CODE">
              <Input placeholder="留空则不发结果短信" />
            </Form.Item>
            <Form.Item
              name="share_desc"
              label="微信分享描述（留空使用默认文案）"
              extra="分享给朋友时显示在标题下方；分享到朋友圈不显示描述。"
            >
              <Input.TextArea
                rows={2}
                maxLength={100}
                showCount
                placeholder="例如：输入姓名和证件号，抽取比赛出场顺序"
              />
            </Form.Item>
            <Form.Item
              name="share_image"
              label="微信分享图片（留空使用默认 /lottery.jpg）"
              extra="支持 https 绝对地址或以 / 开头的站内路径；建议 500×500 方形、100KB 以内。"
            >
              <Input placeholder="https://... 或 /lottery.jpg" />
            </Form.Item>
            {detail.event_id ? (
              <Alert
                type="info"
                showIcon
                title="该抽签关联赛事，比赛时间与地点直接读取赛事信息。"
                description="在赛事编辑中修改比赛日期或地点后，抽签页会自动同步，无需重新导入。"
                style={{ marginBottom: 16 }}
              />
            ) : (
              <>
                <Form.Item
                  name="competition_time"
                  label="比赛时间（每行一个场次）"
                  extra="显示在抽签页；留空则不展示该区块。"
                >
                  <Input.TextArea
                    rows={3}
                    maxLength={300}
                    showCount
                    placeholder={'如：\n12月5日（周六） 古典舞专场\n12月6日（周日） 民族民间舞专场'}
                  />
                </Form.Item>
                <Form.Item name="competition_venue" label="比赛地点">
                  <Input maxLength={100} placeholder="如：上海美兰西湖蜂巢艺术中心" />
                </Form.Item>
              </>
            )}
          </Form>

          <Table<LotteryGroupStat>
            rowKey={(record) => `${record.genre}-${record.age_group}-${record.letter}`}
            columns={groupColumns}
            dataSource={detail.groups}
            pagination={false}
            size="small"
          />
        </>
      )}
    </Modal>
  );
};

export default SettingsLotteryModal;
