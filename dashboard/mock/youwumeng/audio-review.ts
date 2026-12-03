/**
 * 独立音频核对批次 mock：列表/新建/详情/上传/编辑/删除/重新生成 token。
 * 上传为 multipart，mock 不解析文件内容，仅生成演示条目。
 */
import type { Request, Response } from 'express';
import { fail, ok, randomToken, toInt } from './_utils';

interface MockAudioItem {
  id: number;
  session_id: number;
  group_name: string;
  entry_no: string;
  player_name: string;
  program_name: string;
  original_filename: string;
  audio_url: string;
  sort_order: number;
  created_at: string;
}

interface MockAudioSession {
  id: number;
  event_id: number | null;
  title: string;
  token: string;
  created_at: string;
  updated_at: string;
}

const sessions: MockAudioSession[] = [
  {
    id: 1,
    event_id: null,
    title: '2026 秋季赛音频核对',
    token: 'aR7k2mP9',
    created_at: '2026-11-20T10:00:00+08:00',
    updated_at: '2026-11-20T10:00:00+08:00',
  },
];
const items: MockAudioItem[] = [
  {
    id: 1,
    session_id: 1,
    group_name: 'U11',
    entry_no: 'A5',
    player_name: '刘子涵',
    program_name: '卜卦',
    original_filename: 'U11-A5-刘子涵-《卜卦》.mp3',
    audio_url: '/static/materials/mock/audio.mp3',
    sort_order: 1,
    created_at: '2026-11-20T10:00:00+08:00',
  },
];

let nextSessionId = 2;
let nextItemId = 2;

const now = () => new Date().toISOString();

const summarize = (s: MockAudioSession) => ({
  ...s,
  link: `https://mock.example.com/audio-review/${s.token}`,
  item_count: items.filter((item) => item.session_id === s.id).length,
});

const detail = (s: MockAudioSession) => ({
  ...summarize(s),
  items: items.filter((item) => item.session_id === s.id),
});

const findSession = (req: Request) => sessions.find((s) => s.id === toInt(req.params.id));

export default {
  'GET /api/v1/admin/audio-review/sessions': (_req: Request, res: Response) =>
    ok(res, { list: sessions.map(summarize) }),

  'POST /api/v1/admin/audio-review/sessions': (req: Request, res: Response) => {
    const title = String(req.body?.title ?? '').trim();
    if (!title) return fail(res, 40001, '请填写批次名称');
    const session: MockAudioSession = {
      id: nextSessionId++,
      event_id: req.body?.event_id ?? null,
      title,
      token: randomToken(),
      created_at: now(),
      updated_at: now(),
    };
    sessions.unshift(session);
    return ok(res, summarize(session));
  },

  'GET /api/v1/admin/audio-review/sessions/:id': (req: Request, res: Response) => {
    const session = findSession(req);
    if (!session) return fail(res, 40401, '音频核对批次不存在');
    return ok(res, detail(session));
  },

  'POST /api/v1/admin/audio-review/sessions/:id/items': (req: Request, res: Response) => {
    const session = findSession(req);
    if (!session) return fail(res, 40401, '音频核对批次不存在');
    const seq = nextItemId++;
    const item: MockAudioItem = {
      id: seq,
      session_id: session.id,
      group_name: 'U11',
      entry_no: `M${seq}`,
      player_name: `演示选手 ${seq}`,
      program_name: '示例节目',
      original_filename: `U11-M${seq}-演示选手 ${seq}-《示例节目》.mp3`,
      audio_url: '/static/materials/mock/audio.mp3',
      sort_order: seq,
      created_at: now(),
    };
    items.push(item);
    session.updated_at = now();
    return ok(res, item);
  },

  'PATCH /api/v1/admin/audio-review/sessions/:id/items/:itemId': (req: Request, res: Response) => {
    const session = findSession(req);
    if (!session) return fail(res, 40401, '音频核对批次不存在');
    const item = items.find(
      (row) => row.id === toInt(req.params.itemId) && row.session_id === session.id,
    );
    if (!item) return fail(res, 40401, '音频条目不存在');
    const body = req.body ?? {};
    for (const key of ['group_name', 'entry_no', 'player_name', 'program_name'] as const) {
      if (typeof body[key] === 'string') item[key] = body[key];
    }
    if (typeof body.sort_order === 'number') item.sort_order = body.sort_order;
    session.updated_at = now();
    return ok(res, item);
  },

  'DELETE /api/v1/admin/audio-review/sessions/:id/items/:itemId': (req: Request, res: Response) => {
    const session = findSession(req);
    if (!session) return fail(res, 40401, '音频核对批次不存在');
    const index = items.findIndex(
      (row) => row.id === toInt(req.params.itemId) && row.session_id === session.id,
    );
    if (index < 0) return fail(res, 40401, '音频条目不存在');
    items.splice(index, 1);
    session.updated_at = now();
    return ok(res, {});
  },

  'POST /api/v1/admin/audio-review/sessions/:id/token': (req: Request, res: Response) => {
    const session = findSession(req);
    if (!session) return fail(res, 40401, '音频核对批次不存在');
    session.token = randomToken();
    session.updated_at = now();
    return ok(res, summarize(session));
  },

  'DELETE /api/v1/admin/audio-review/sessions/:id': (req: Request, res: Response) => {
    const index = sessions.findIndex((s) => s.id === toInt(req.params.id));
    if (index < 0) return fail(res, 40401, '音频核对批次不存在');
    const [removed] = sessions.splice(index, 1);
    for (let i = items.length - 1; i >= 0; i -= 1) {
      if (items[i].session_id === removed.id) items.splice(i, 1);
    }
    return ok(res, {});
  },
};
