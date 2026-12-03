import React from 'react';

interface CompetitionInfoProps {
  /** 比赛时间，每行一个场次 */
  time?: string;
  /** 比赛地点 */
  venue?: string;
}

/** 把「日期 场次」按第一个空白拆成主次两段，沿用原有视觉层级。 */
function splitLine(line: string): { lead: string; rest: string } {
  const index = line.search(/\s/);
  if (index <= 0) {
    return { lead: line, rest: '' };
  }
  return { lead: line.slice(0, index), rest: line.slice(index + 1).trim() };
}

/**
 * 比赛时间与地点。
 *
 * 关联赛事时由服务端读取赛事日期与场馆；Excel 抽签未关联赛事时用后台填写的内容。
 * 两者都为空时不渲染该区块。
 */
const CompetitionInfo: React.FC<CompetitionInfoProps> = ({ time, venue }) => {
  const lines = (time ?? '')
    .split('\n')
    .map((line) => line.trim())
    .filter(Boolean);
  const address = (venue ?? '').trim();
  if (lines.length === 0 && !address) {
    return null;
  }

  return (
    <section className="lp-venue" aria-label="比赛时间与地点">
      {lines.length > 0 && (
        <div className="lp-venue-block">
          <p className="lp-venue-label">比赛时间</p>
          <ul className="lp-venue-dates">
            {lines.map((line) => {
              const { lead, rest } = splitLine(line);
              return (
                <li key={line} className="lp-venue-line">
                  <strong>{lead}</strong>
                  {rest && <span>{rest}</span>}
                </li>
              );
            })}
          </ul>
        </div>
      )}
      {address && (
        <div className="lp-venue-block">
          <p className="lp-venue-label">比赛地点</p>
          <p className="lp-venue-line lp-venue-address">{address}</p>
        </div>
      )}
    </section>
  );
};

export default CompetitionInfo;
