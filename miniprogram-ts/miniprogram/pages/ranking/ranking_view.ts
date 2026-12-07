import type {
  InstitutionRankEntry,
  RankingDirectEntry,
  RankingEntry,
} from "../../types/models";
import { formatEventFee } from "../../utils/event";

export interface DirectView extends RankingDirectEntry {
  awardText: string;
  initial: string;
}

export interface RankView extends RankingEntry {
  isNew: boolean;
  changeText: string;
  changeTone: "up" | "down" | "same";
  showAdvanceLine: boolean;
  rankText: string;
  initial: string;
}

export interface InstitutionView extends InstitutionRankEntry {
  honorText: string;
}

const AWARD_LABELS: Record<string, string> = {
  champion: "冠军",
  runner_up: "亚军",
  third: "季军",
  elite_dancer: "菁英舞者",
  special_gold: "特金奖",
  gold: "金奖",
  silver: "银奖",
};

export function awardText(item: RankingDirectEntry["awards"]): string {
  return item
    .map((award) => {
      const label = AWARD_LABELS[award.award] ?? award.award;
      return award.prize_amount > 0
        ? `${award.event_name} · ${label} ${formatEventFee(award.prize_amount)}`
        : `${award.event_name} · ${label}`;
    })
    .join("；");
}

export function rankView(item: RankingEntry, quota: number): RankView {
  const isNew = item.prev_rank <= 0;
  const change = item.rank_change;
  return {
    ...item,
    isNew,
    changeTone: change > 0 ? "up" : change < 0 ? "down" : "same",
    changeText: isNew ? "新上榜" : change > 0 ? `↑ ${change}` : change < 0 ? `↓ ${-change}` : "—",
    showAdvanceLine: item.rank === quota,
    rankText: String(item.rank).padStart(2, "0"),
    initial: item.name.slice(-1),
  };
}

/** 按姓名本地过滤（接口整榜返回，前端不额外请求）。 */
export function filterByName<T extends { name: string }>(list: T[], keyword: string): T[] {
  const key = keyword.trim();
  if (!key) {
    return list;
  }
  return list.filter((item) => item.name.includes(key));
}
