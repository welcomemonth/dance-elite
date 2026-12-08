import { useParams } from '@umijs/max';
import React, { useEffect, useMemo, useState } from 'react';
import { naturalCompare } from '@/utils/natural-sort';
import { useWechatShare } from '@/utils/wechat-share';
import AudioPlayer from './player';
import { fetchAudioReview, type AudioReviewEntry } from './service';
import './style.css';

/** 列表条目展示名：姓名 · 节目名 */
function displayName(entry: AudioReviewEntry): string {
  return entry.program_name
    ? `${entry.player_name} · ${entry.program_name}`
    : entry.player_name;
}

/** 去掉音频扩展名，用于展示原始文件名。 */
function stripAudioExt(name: string): string {
  return name.replace(/\.(mp3|wav)$/i, '');
}

/** 列表/播放器标题：批次来源优先展示原文件名，赛事来源回退姓名 · 节目名。 */
function listLabel(entry: AudioReviewEntry): string {
  return entry.original_filename
    ? stripAudioExt(entry.original_filename)
    : displayName(entry);
}

/** 搜索文本：姓名/节目名 + 原文件名（批次上传时才有）。 */
function searchText(entry: AudioReviewEntry): string {
  return `${displayName(entry)} ${entry.original_filename ?? ''}`.toLowerCase();
}

/** 从音频 URL 提取扩展名（如 MP3/WAV），用于列表徽章展示 */
function extOf(url: string): string {
  const m = url.match(/\.(mp3|wav)$/i);
  return m ? m[1].toUpperCase() : '';
}

/** 相对站内路径转为绝对地址，供微信分享缩略图使用。 */
function absoluteAsset(path: string): string {
  return /^https?:\/\//i.test(path)
    ? path
    : new URL(path, window.location.origin).href;
}

const AudioReviewPage: React.FC = () => {
  const { token } = useParams<{ token: string }>();

  const [entries, setEntries] = useState<AudioReviewEntry[]>([]);
  const [eventName, setEventName] = useState('');
  const [coverUrl, setCoverUrl] = useState('/cover.jpg');
  const [loadState, setLoadState] = useState<'loading' | 'error' | 'done'>('loading');
  const [keyword, setKeyword] = useState('');
  const [current, setCurrent] = useState<AudioReviewEntry | null>(null);
  const [playerError, setPlayerError] = useState('');

  useEffect(() => {
    if (!token) {
      setLoadState('error');
      return;
    }
    let cancelled = false;
    fetchAudioReview(token)
      .then((data) => {
        if (cancelled) return;
        setEventName(data.event_name);
        setCoverUrl(data.cover_image_url || '/cover.jpg');
        setEntries(data.entries);
        setLoadState('done');
        document.title = `伴奏校对 | ${data.event_name}`;
      })
      .catch(() => {
        if (!cancelled) {
          setLoadState('error');
        }
      });
    return () => {
      cancelled = true;
    };
  }, [token]);

  // 关键词过滤：姓名/节目名/原文件名；默认按上传时间倒序（最新在前），时间相同按文件名
  const filtered = useMemo(() => {
    const kw = keyword.trim().toLowerCase();
    const list = kw
      ? entries.filter((entry) => searchText(entry).includes(kw))
      : entries;
    return [...list].sort((a, b) => {
      const ta = Date.parse(a.updated_at) || 0;
      const tb = Date.parse(b.updated_at) || 0;
      if (ta !== tb) {
        return tb - ta;
      }
      return naturalCompare(
        a.original_filename || displayName(a),
        b.original_filename || displayName(b),
      );
    });
  }, [entries, keyword]);

  // 微信内转发：标题用赛事/批次名称，摘要说明当前页面用途，缩略图复用封面图。
  useWechatShare(
    loadState === 'done' && eventName
      ? {
          title: `伴奏校对 | ${eventName}`,
          desc: '点击打开伴奏校对页面，试听并核对比赛伴奏音频。',
          link: window.location.href.split('#')[0],
          imgUrl: absoluteAsset(coverUrl),
        }
      : null,
  );

  const backToList = () => {
    setCurrent(null);
    setPlayerError('');
  };

  // 音频加载 / 播放错误：用 HEAD 探测区分「文件不存在(404)」与「播放失败」
  const handleAudioError = (entry: AudioReviewEntry) => {
    fetch(entry.audio_url, { method: 'HEAD' })
      .then((res) => {
        setPlayerError(res.status === 404 ? '音频文件不存在' : '音频播放失败');
      })
      .catch(() => setPlayerError('音频播放失败'));
  };

  const renderListView = () => (
    <div className="audio-review-page">
      <header className="ar-cover">
        <img src={coverUrl} alt="顶部图片" />
      </header>

      <div className="ar-search-bar">
        <input
          type="text"
          value={keyword}
          onChange={(e) => setKeyword(e.target.value)}
          placeholder="搜索选手姓名或节目名..."
          autoComplete="off"
          spellCheck={false}
        />
      </div>

      {loadState === 'loading' && <div className="ar-hint">加载中...</div>}

      {loadState === 'error' && <div className="ar-hint">加载失败，请刷新重试</div>}

      {loadState === 'done' && entries.length === 0 && (
        <div className="ar-hint">暂无音频</div>
      )}

      {loadState === 'done' && entries.length > 0 && filtered.length === 0 && (
        <div className="ar-hint">暂无匹配</div>
      )}

      {loadState === 'done' && filtered.length > 0 && (
        <>
          <ul className="ar-audio-list">
            {filtered.map((entry) => (
              <li
                key={entry.audio_url}
                className="ar-audio-item"
                onClick={() => {
                  setPlayerError('');
                  setCurrent(entry);
                }}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' || e.key === ' ') {
                    e.preventDefault();
                    setPlayerError('');
                    setCurrent(entry);
                  }
                }}
              >
                <span className="ar-audio-item-icon" aria-hidden="true">
                  <svg viewBox="0 0 24 24" width="14" height="14" fill="currentColor" aria-hidden="true" focusable="false">
                    <path d="M8 5v14l11-7z" />
                  </svg>
                </span>
                <span className="ar-audio-item-name">{listLabel(entry)}</span>
                {extOf(entry.audio_url) && (
                  <span className="ar-audio-item-badge">{extOf(entry.audio_url)}</span>
                )}
              </li>
            ))}
          </ul>
          <div className="ar-list-count">
            {keyword.trim() ? `匹配 ${filtered.length} 首` : `共 ${filtered.length} 首 · 点击即可播放`}
          </div>
        </>
      )}
    </div>
  );

  const renderPlayerView = () => (
    <div className="audio-review-page">
      <header className="ar-cover">
        <img src={coverUrl} alt="顶部图片" />
      </header>

      <div className="ar-player-body">
        <div className="ar-player-panel">
          <p className="ar-player-eyebrow">伴奏校对</p>
          <h1 className="ar-song-name">{listLabel(current!)}</h1>

          <AudioPlayer
            src={current!.audio_url}
            onError={() => handleAudioError(current!)}
            onPlaying={() => setPlayerError('')}
          />

          {playerError && (
            <div className="ar-hint ar-player-error">{playerError}</div>
          )}
        </div>

        <button type="button" className="ar-back-btn" onClick={backToList}>
          ← 返回列表
        </button>
      </div>
    </div>
  );

  return current ? renderPlayerView() : renderListView();
};

export default AudioReviewPage;
