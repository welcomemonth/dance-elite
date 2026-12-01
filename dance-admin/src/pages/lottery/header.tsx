import React from 'react';

/** 顶部标识：黄色方形标记 + 优舞盟 + 赛事抽签。 */
export const BrandTopline: React.FC = () => (
  <div className="lp-topline">
    <span className="lp-brand">
      <span className="lp-brand-mark" aria-hidden="true">
        优
      </span>
      优舞盟
    </span>
    <span className="lp-topline-meta">赛事抽签</span>
  </div>
);

/** 正常页面标题：赛事名称（舞种与场次信息由 CompetitionInfo 展示）。 */
export const PageHeader: React.FC<{
  eventName: string;
}> = ({ eventName }) => (
  <header className="lp-header">
    <p className="lp-eyebrow">December · On Stage</p>
    <h1 className="lp-title">{eventName}</h1>
  </header>
);

/** 链接无效时的标题：不展示抽签表单。 */
export const InvalidLinkHeader: React.FC<{
  title?: string;
  sub?: string;
}> = ({
  title = '链接无效或已失效',
  sub = '请联系赛事客服获取最新的抽签链接。',
}) => (
  <header className="lp-header">
    <p className="lp-eyebrow">Link Expired</p>
    <h1 className="lp-title">{title}</h1>
    <p className="lp-sub">{sub}</p>
  </header>
);
