import React from 'react';

/**
 * 比赛时间与地点。
 *
 * 本次赛事时间紧，内容先按当前场次固定写死；后续应改为随赛事配置下发。
 */
const COMPETITION_DATES = [
  { date: '12月5日（周六）', session: '古典舞专场' },
  { date: '12月6日（周日）', session: '民族民间舞专场' },
];

const CompetitionInfo: React.FC = () => (
  <section className="lp-venue" aria-label="比赛时间与地点">
    <div className="lp-venue-block">
      <p className="lp-venue-label">比赛时间</p>
      <ul className="lp-venue-dates">
        {COMPETITION_DATES.map((item) => (
          <li key={item.date} className="lp-venue-line">
            <strong>{item.date}</strong>
            <span>{item.session}</span>
          </li>
        ))}
      </ul>
    </div>
    <div className="lp-venue-block">
      <p className="lp-venue-label">比赛地点</p>
      <p className="lp-venue-line lp-venue-address">上海美兰西湖蜂巢艺术中心</p>
    </div>
  </section>
);

export default CompetitionInfo;
