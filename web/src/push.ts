// The browser's side of notifications. A subscription's endpoint is a secret
// shared with this server only.

export const canPush = () => 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window

/** iPhones and iPads push only to sites added to the home screen. */
export const needsHomeScreen = () => !canPush() && /iPad|iPhone|iPod/.test(navigator.userAgent)

export async function currentPush(): Promise<PushSubscription | null> {
  if (!canPush()) return null
  const worker = await navigator.serviceWorker.getRegistration()
  return (await worker?.pushManager.getSubscription()) ?? null
}

export async function newPush(key: string): Promise<{ endpoint: string; keys?: Record<string, string> }> {
  await navigator.serviceWorker.register('/sw.js')
  const { pushManager } = await navigator.serviceWorker.ready
  const options = { userVisibleOnly: true, applicationServerKey: key }
  const subscription = await pushManager.subscribe(options).catch(async (err) => {
    // One made for other keys has to go first.
    const old = await pushManager.getSubscription()
    if (!old) throw err
    await old.unsubscribe()
    return pushManager.subscribe(options)
  })
  const { endpoint, keys } = subscription.toJSON()
  return { endpoint: endpoint!, keys }
}
