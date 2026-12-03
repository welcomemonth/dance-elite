import React from 'react';

/** 退费说明的具体条目 */
const POLICY_POINTS = [
  { label: '抽签通知发布前', text: '，可无偿退赛；' },
  { label: '抽签通知发布后至抽签结束前', text: '，个人原因临时退赛，报名费扣除50%；' },
  { label: '抽签结束后', text: '，结果不予更改，个人原因临时退赛，报名费扣除80%；' },
  { label: '因伤病无法参赛', text: '，凭医院诊断证明均可顺延赛事、不扣费。' },
];

/** 退费说明组件 */
const RefundPolicy: React.FC = () => (
  <section className="lp-policy" aria-labelledby="lp-policy-title">
    <div className="lp-policy-head">
      <h2 className="lp-policy-title" id="lp-policy-title">
        退费说明
      </h2>
      <span className="lp-policy-tag">Refund Policy</span>
    </div>
    <p className="lp-policy-intro">
      为确保赛事的严肃性与规范性：
    </p>
    <ul className="lp-policy-list">
      {POLICY_POINTS.map((point, index) => (
        <li key={point.label} className="lp-policy-item">
          <span className="lp-policy-mark" aria-hidden="true">
            {index + 1}
          </span>
          <p className="lp-policy-text">
            {point.label}{point.text}
          </p>
        </li>
      ))}
    </ul>
    {/* 补充图片底部的红色提示文字，如果原设计不需要可以删除此段落  */}
    <p  className="lp-policy-footer" style={{ color: '#040404', marginTop: '16px', fontSize: '14px' }}>
      国舞菁英为积分晋级赛制，临时退赛会影响各榜单名额、奖金金额与晋级结果，故此规则从严执行，感谢理解～
    </p>
  </section>
);

export default RefundPolicy;