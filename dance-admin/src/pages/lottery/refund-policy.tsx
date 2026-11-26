import React from 'react';

/** 抽签页固定的退费规则：抽签前可无偿退赛，抽签后从严执行。 */
const POLICY_POINTS = [
  { label: '抽签前', text: '可无偿退赛。' },
  { label: '抽签结束后', text: '不予更改，规则从严执行。' },
  { label: '个人原因临时退赛', text: '报名费扣除 50%。' },
  { label: '因伤病无法参赛', text: '凭医院诊断证明可顺延赛事、不扣费。' },
];

/** 退费办法区块：让家长在抽签前明确退赛规则。 */
const RefundPolicy: React.FC = () => (
  <section className="lp-policy" aria-labelledby="lp-policy-title">
    <div className="lp-policy-head">
      <h2 className="lp-policy-title" id="lp-policy-title">
        退费办法
      </h2>
      <span className="lp-policy-tag">Refund Policy</span>
    </div>
    <p className="lp-policy-intro">
      国舞菁英为积分晋级赛制，临时退赛会影响榜单名额与晋级结果。
    </p>
    <ul className="lp-policy-list">
      {POLICY_POINTS.map((point, index) => (
        <li key={point.label} className="lp-policy-item">
          <span className="lp-policy-mark" aria-hidden="true">
            {index + 1}
          </span>
          <p className="lp-policy-text">
            <strong>{point.label}</strong>：{point.text}
          </p>
        </li>
      ))}
    </ul>
  </section>
);

export default RefundPolicy;
