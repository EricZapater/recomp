import { fetchVapidKey, subscribePush, unsubscribePush } from '../api/push';

export interface PushEnvironment {
  isIOS: boolean;
  isStandalone: boolean;
  isSupported: boolean;
  permission: NotificationPermission | 'unsupported';
}

export function urlBase64ToUint8Array(base64String: string): Uint8Array<ArrayBuffer> {
  const padding = '='.repeat((4 - (base64String.length % 4)) % 4);
  const base64 = (base64String + padding).replace(/-/g, '+').replace(/_/g, '/');
  const rawData = window.atob(base64);
  const buffer = new ArrayBuffer(rawData.length);
  const outputArray = new Uint8Array(buffer);
  for (let i = 0; i < rawData.length; i += 1) {
    outputArray[i] = rawData.charCodeAt(i);
  }
  return outputArray;
}

export function detectPushEnvironment(): PushEnvironment {
  const ua = typeof navigator !== 'undefined' ? navigator.userAgent : '';
  const isIOS = /iPad|iPhone|iPod/.test(ua) || (ua.includes('Mac') && 'ontouchend' in document);
  const navWithStandalone = typeof navigator !== 'undefined' ? (navigator as Navigator & { standalone?: boolean }) : undefined;
  const isStandalone =
    (typeof window !== 'undefined' && window.matchMedia?.('(display-mode: standalone)').matches) ||
    Boolean(navWithStandalone?.standalone);

  const isSupported =
    typeof window !== 'undefined' &&
    'Notification' in window &&
    'serviceWorker' in navigator &&
    'PushManager' in window;

  const permission: NotificationPermission | 'unsupported' =
    typeof window !== 'undefined' && 'Notification' in window ? Notification.permission : 'unsupported';

  return { isIOS, isStandalone, isSupported, permission };
}

export async function getActiveBrowserSubscription(): Promise<PushSubscription | null> {
  if (typeof navigator === 'undefined' || !('serviceWorker' in navigator) || !('PushManager' in window)) {
    return null;
  }
  const registration = await navigator.serviceWorker.ready;
  return registration.pushManager.getSubscription();
}

export async function subscribeCurrentDevice(forceResubscribe = false): Promise<PushSubscription> {
  const env = detectPushEnvironment();
  if (!env.isSupported) {
    if (env.isIOS && !env.isStandalone) {
      throw new Error("A iOS cal instal·lar l'app a la pantalla d'inici abans d'activar les notificacions.");
    }
    throw new Error('Aquest navegador no suporta notificacions Web Push.');
  }

  let permission = Notification.permission;
  if (permission === 'default') {
    permission = await Notification.requestPermission();
  }
  if (permission !== 'granted') {
    throw new Error('Has denegat el permís de notificacions al navegador.');
  }

  const registration = await navigator.serviceWorker.register('/sw.js');
  await navigator.serviceWorker.ready;

  let subscription = await registration.pushManager.getSubscription();
  if (subscription && forceResubscribe) {
    await subscription.unsubscribe().catch(() => {});
    subscription = null;
  }
  if (!subscription) {
    const vapidKey = await fetchVapidKey();
    if (!vapidKey) {
      throw new Error('No s’ha pogut obtenir la clau pública VAPID del servidor.');
    }
    subscription = await registration.pushManager.subscribe({
      userVisibleOnly: true,
      applicationServerKey: urlBase64ToUint8Array(vapidKey),
    });
  }

  const json = subscription.toJSON();
  const p256dh = json.keys?.p256dh ?? '';
  const auth = json.keys?.auth ?? '';
  if (!subscription.endpoint || !p256dh || !auth) {
    throw new Error('El navegador ha retornat una subscripció incompleta.');
  }

  await subscribePush({
    endpoint: subscription.endpoint,
    keys: { p256dh, auth },
  });

  return subscription;
}

export async function unsubscribeCurrentDevice(): Promise<void> {
  const sub = await getActiveBrowserSubscription();
  if (!sub) return;
  const endpoint = sub.endpoint;
  try {
    await unsubscribePush(endpoint);
  } finally {
    await sub.unsubscribe();
  }
}
