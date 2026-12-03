import { useEffect } from 'react';

/**
 * 微信公众号 JS-SDK 自定义分享（标题 / 描述 / 缩略图）。
 *
 * 用法：
 *   setupWechatShare({ title, desc, link, imgUrl });      // 命令式，任意页面
 *   useWechatShare({ title, desc, link, imgUrl });        // React 页面
 *
 * 非微信浏览器自动跳过；签名接口失败也静默忽略，不影响页面主流程。
 */

export interface WechatSharePayload {
  /** 分享卡片标题 */
  title: string;
  /** 分享卡片描述（分享到朋友圈时不展示） */
  desc?: string;
  /** 分享链接，通常传当前页面 URL（内部会去掉 # 片段） */
  link: string;
  /** 缩略图绝对地址，建议 500×500、HTTPS */
  imgUrl: string;
}

export interface UseWechatShareOptions extends WechatSharePayload {
  /** 为 false 时不配置（默认 true） */
  enabled?: boolean;
}

interface WxShareData {
  title: string;
  desc?: string;
  link: string;
  imgUrl: string;
}

interface WxApi {
  config: (options: {
    debug: boolean;
    appId: string;
    timestamp: number;
    nonceStr: string;
    signature: string;
    jsApiList: string[];
  }) => void;
  ready: (callback: () => void) => void;
  error: (callback: (error: unknown) => void) => void;
  updateAppMessageShareData?: (data: WxShareData) => void;
  updateTimelineShareData?: (data: Omit<WxShareData, 'desc'>) => void;
  onMenuShareAppMessage?: (data: WxShareData) => void;
  onMenuShareTimeline?: (data: Omit<WxShareData, 'desc'>) => void;
}

interface JSSDKConfigData {
  app_id: string;
  timestamp: number;
  nonce_str: string;
  signature: string;
}

interface ApiEnvelope<T> {
  code: number;
  message: string;
  data: T;
}

const WX_SDK_URL = 'https://res.wx.qq.com/open/js/jweixin-1.6.0.js';

let sdkPromise: Promise<void> | null = null;
const signatureCache = new Map<string, JSSDKConfigData>();

function getWxApi(): WxApi | undefined {
  return (window as Window & { wx?: WxApi }).wx;
}

function isWechatBrowser(): boolean {
  return /MicroMessenger/i.test(window.navigator.userAgent);
}

/** 动态加载微信 JS-SDK，只加载一次。 */
function loadWxSdk(): Promise<void> {
  if (getWxApi()) {
    return Promise.resolve();
  }
  if (sdkPromise) {
    return sdkPromise;
  }
  sdkPromise = new Promise<void>((resolve, reject) => {
    const script = document.createElement('script');
    script.src = WX_SDK_URL;
    script.async = true;
    script.onload = () => resolve();
    script.onerror = () => {
      sdkPromise = null;
      reject(new Error('load wechat js-sdk failed'));
    };
    document.head.appendChild(script);
  });
  return sdkPromise;
}

/** 向服务端换取页面 URL 对应的 wx.config 签名（同一 URL 缓存）。 */
async function fetchJSSDKConfig(url: string): Promise<JSSDKConfigData> {
  const cached = signatureCache.get(url);
  if (cached) {
    return cached;
  }
  const response = await fetch(
    `/h5/wechat/js-sdk-config?url=${encodeURIComponent(url)}`,
    { headers: { Accept: 'application/json' } },
  );
  if (!response.ok) {
    throw new Error(`js-sdk-config http ${response.status}`);
  }
  const body = (await response.json()) as ApiEnvelope<JSSDKConfigData>;
  if (body.code !== 0 || !body.data) {
    throw new Error(body.message || 'js-sdk-config failed');
  }
  signatureCache.set(url, body.data);
  return body.data;
}

/** 配置当前页面的微信分享卡片。 */
export async function setupWechatShare(
  payload: WechatSharePayload,
): Promise<void> {
  if (typeof window === 'undefined' || !isWechatBrowser()) {
    return;
  }
  const link = payload.link.split('#')[0];
  const title = payload.title.trim();
  if (!link || !title || !payload.imgUrl) {
    return;
  }

  try {
    const config = await fetchJSSDKConfig(link);
    await loadWxSdk();
    const wx = getWxApi();
    if (!wx) {
      return;
    }

    await new Promise<void>((resolve) => {
      wx.ready(() => {
        const message: WxShareData = {
          title,
          desc: payload.desc ?? '',
          link,
          imgUrl: payload.imgUrl,
        };
        wx.updateAppMessageShareData?.(message);
        wx.onMenuShareAppMessage?.(message);

        const timeline = { title, link, imgUrl: payload.imgUrl };
        wx.updateTimelineShareData?.(timeline);
        wx.onMenuShareTimeline?.(timeline);
        resolve();
      });
      wx.error((error) => {
        // 常见原因：JS 接口安全域名未配置、服务器出口 IP 不在公众号白名单。
        console.warn('[wechat-share] wx.config 失败', error);
        resolve();
      });
      wx.config({
        debug: false,
        appId: config.app_id,
        timestamp: config.timestamp,
        nonceStr: config.nonce_str,
        signature: config.signature,
        jsApiList: [
          'updateAppMessageShareData',
          'updateTimelineShareData',
          'onMenuShareAppMessage',
          'onMenuShareTimeline',
        ],
      });
    });
  } catch (error) {
    // 分享配置失败不阻断页面主流程，但要留下排查线索。
    console.warn('[wechat-share] 分享配置失败', error);
  }
}

/** React Hook：依赖变化时重新配置分享卡片。 */
export function useWechatShare(options: UseWechatShareOptions | null): void {
  const enabled = options?.enabled ?? true;
  const title = options?.title ?? '';
  const desc = options?.desc ?? '';
  const link = options?.link ?? '';
  const imgUrl = options?.imgUrl ?? '';

  useEffect(() => {
    if (!enabled || !title || !link || !imgUrl) {
      return;
    }
    void setupWechatShare({ title, desc, link, imgUrl });
  }, [enabled, title, desc, link, imgUrl]);
}
