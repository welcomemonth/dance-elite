import type { ActionType, ProColumns } from '@ant-design/pro-components';
import {
  ModalForm,
  PageContainer,
  ProFormDigit,
  ProFormSwitch,
  ProFormText,
  ProFormTextArea,
  ProTable,
} from '@ant-design/pro-components';
import { useAccess } from '@umijs/max';
import { App, Button, Popconfirm, Space, Tag, Typography } from 'antd';
import React, { useRef } from 'react';
import {
  createAddOn,
  deleteAddOn,
  listAddOns,
  updateAddOn,
} from '@/services/youwumeng/addOns';
import { formatDateTime, formatMoney } from '@/services/youwumeng/format';
import type { AddOnInput, AddOnService } from '@/services/youwumeng/typings';

/** 表单以「元」录入，提交前换算为「分」 */
interface AddOnFormValues {
  name: string;
  priceYuan: number;
  summary?: string;
  detail?: string;
  enabled?: boolean;
}

function toAddOnInput(values: AddOnFormValues): AddOnInput {
  return {
    name: values.name.trim(),
    price: Math.round((values.priceYuan ?? 0) * 100),
    summary: values.summary?.trim() ?? '',
    detail: values.detail?.trim() ?? '',
    enabled: values.enabled ?? true,
  };
}

/** 增值服务管理（全站统一目录，不关联赛事） */
const AddOns: React.FC = () => {
  const { message } = App.useApp();
  const access = useAccess();
  const actionRef = useRef<ActionType>(null);

  const columns: ProColumns<AddOnService>[] = [
    { title: '名称', dataIndex: 'name', width: 160 },
    {
      title: '单价（/位）',
      dataIndex: 'price',
      width: 130,
      render: (_, r) => formatMoney(r.price),
    },
    {
      title: '摘要',
      dataIndex: 'summary',
      ellipsis: true,
      render: (_, r) => r.summary || '-',
    },
    {
      title: '状态',
      dataIndex: 'enabled',
      width: 90,
      render: (_, r) =>
        r.enabled ? <Tag color="success">启用</Tag> : <Tag color="default">已停用</Tag>,
    },
    {
      title: '更新时间',
      dataIndex: 'updated_at',
      width: 150,
      render: (_, r) => formatDateTime(r.updated_at),
    },
  ];

  if (access.canAdmin) {
    columns.push({
      title: '操作',
      valueType: 'option',
      width: 160,
      render: (_, r) => (
        <Space size={8}>
          <ModalForm<AddOnFormValues>
            title={`编辑增值服务：${r.name}`}
            trigger={<Typography.Link>编辑</Typography.Link>}
            initialValues={{
              name: r.name,
              priceYuan: r.price / 100,
              summary: r.summary,
              detail: r.detail,
              enabled: r.enabled,
            }}
            modalProps={{ destroyOnClose: true }}
            onFinish={async (values) => {
              await updateAddOn(r.id, toAddOnInput(values));
              message.success('已保存');
              actionRef.current?.reload();
              return true;
            }}
          >
            <ProFormText name="name" label="名称" rules={[{ required: true, message: '请输入名称' }]} />
            <ProFormDigit
              name="priceYuan"
              label="单价（元/位）"
              min={0}
              precision={2}
              fieldProps={{ prefix: '¥' }}
              rules={[{ required: true, message: '请输入单价' }]}
            />
            <ProFormText name="summary" label="摘要" placeholder="一行展示文案" />
            <ProFormTextArea name="detail" label="详细说明" fieldProps={{ rows: 3 }} />
            <ProFormSwitch name="enabled" label="启用" />
          </ModalForm>
          <Popconfirm
            title="删除增值服务"
            description="删除后小程序将不再展示；历史订单快照不受影响。"
            onConfirm={async () => {
              await deleteAddOn(r.id);
              message.success('已删除');
              actionRef.current?.reload();
            }}
          >
            <Typography.Link type="danger">删除</Typography.Link>
          </Popconfirm>
        </Space>
      ),
    });
  }

  return (
    <PageContainer title={false}>
      <ProTable<AddOnService>
        headerTitle="增值服务"
        rowKey="id"
        actionRef={actionRef}
        columns={columns}
        search={false}
        options={false}
        pagination={false}
        request={async () => {
          const data = await listAddOns();
          return { data: data.list, total: data.total, success: true };
        }}
        toolBarRender={() =>
          access.canAdmin
            ? [
                <ModalForm<AddOnFormValues>
                  key="create"
                  title="新建增值服务"
                  trigger={<Button type="primary">新建增值服务</Button>}
                  initialValues={{ enabled: true, priceYuan: 0 }}
                  modalProps={{ destroyOnClose: true }}
                  onFinish={async (values) => {
                    await createAddOn(toAddOnInput(values));
                    message.success('已创建');
                    actionRef.current?.reload();
                    return true;
                  }}
                >
                  <ProFormText name="name" label="名称" rules={[{ required: true, message: '请输入名称' }]} />
                  <ProFormDigit
                    name="priceYuan"
                    label="单价（元/位）"
                    min={0}
                    precision={2}
                    fieldProps={{ prefix: '¥' }}
                    rules={[{ required: true, message: '请输入单价' }]}
                  />
                  <ProFormText name="summary" label="摘要" placeholder="一行展示文案" />
                  <ProFormTextArea name="detail" label="详细说明" fieldProps={{ rows: 3 }} />
                  <ProFormSwitch name="enabled" label="启用" />
                </ModalForm>,
              ]
            : []
        }
      />
    </PageContainer>
  );
};

export default AddOns;
