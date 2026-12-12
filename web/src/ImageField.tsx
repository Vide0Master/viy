// A picture is cut to its frame and shrunk here; only the result is sent.
import { useEffect, useRef, useState } from 'react'
import Cropper, { type Area } from 'react-easy-crop'
import 'react-easy-crop/react-easy-crop.css'
import { errorCode, imageUrl, request, type ErrorCode, type ImageKind } from './api'
import { Segmented, Button } from './Controls'
import { FileDialog } from './FileDialog'
import { Actions } from './Modal'
import { ConfirmButton } from './Groups'
import { languages, type Language } from './i18n'
import { outputSize } from './rules'

// `bare` leaves out the frame, the preview and the buttons: only the dialog stays, opened and closed by `show` and `onHide`.
type Props = { language: Language; kind: ImageKind; label: string; version?: string; aspects: number[]; longest: number; onSaved: () => Promise<void>; bare?: boolean; show?: boolean; onHide?: () => void }

async function cut(url: string, area: Area, longest: number, vector: boolean) {
  const image = new Image()
  image.src = url
  await image.decode()
  const size = outputSize(area.width, area.height, longest, vector)
  const canvas = document.createElement('canvas')
  Object.assign(canvas, size)
  const scale = size.width / area.width
  // The frame may reach past the picture: what it leaves empty stays transparent.
  canvas.getContext('2d')!.drawImage(image, -area.x * scale, -area.y * scale, image.naturalWidth * scale, image.naturalHeight * scale)
  let blob: Blob | null = null
  // Smaller if it can be: reverse proxies often refuse more than 1 MB.
  for (const quality of [0.92, 0.82, 0.7]) {
    blob = await new Promise<Blob | null>((done) => canvas.toBlob(done, 'image/webp', quality))
    if (blob && blob.size < 1_000_000) break
  }
  if (!blob) throw new Error('canvas')
  return blob
}

export function ImageField({ language, kind, label, version, aspects, longest, onSaved, bare, show, onHide }: Props) {
  const t = languages[language]
  const a = t.appearance
  const [file, setFile] = useState<{ url: string; vector: boolean }>()
  const [aspect, setAspect] = useState(aspects[0])
  const [crop, setCrop] = useState({ x: 0, y: 0 })
  const [zoom, setZoom] = useState(1)
  const [area, setArea] = useState<Area>()
  const [error, setError] = useState<ErrorCode | 'picture'>()
  const [busy, setBusy] = useState(false)
  const box = useRef<HTMLDivElement>(null)
  const [opened, setOpen] = useState(false)
  const open = show ?? opened
  // The whole picture to begin with, a small one enlarged to it.
  const [fit, setFit] = useState<'horizontal-cover' | 'vertical-cover'>('horizontal-cover')
  useEffect(() => () => { if (file) URL.revokeObjectURL(file.url) }, [file])

  function choose(chosen?: File) {
    setError(undefined)
    setCrop({ x: 0, y: 0 })
    setZoom(1)
    setArea(undefined)
    setFile(chosen && { url: URL.createObjectURL(chosen), vector: chosen.type === 'image/svg+xml' })
  }

  async function send(change: () => Promise<void>) {
    setBusy(true)
    setError(undefined)
    try {
      await change()
      await onSaved()
      setOpen(false)
      onHide?.()
      setFile(undefined)
    } catch (err) {
      setError(errorCode(err))
    } finally {
      setBusy(false)
    }
  }

  async function save() {
    let blob: Blob
    try {
      blob = await cut(file!.url, area!, longest, file!.vector)
    } catch {
      return setError('picture')
    }
    await send(() => request('PUT', `/api/brand/${kind}`, blob, 60000))
  }

  const close = () => {
    setOpen(false)
    onHide?.()
    choose(undefined)
  }
  const problem = error && <p role="alert" className="text-sm text-red-700">{error === 'picture' ? a.badPicture : t.errors[error]}</p>

  const dialog = (
      <FileDialog t={t} title={label} hint={t.files.drop} or={t.files.or} accept="image/*" open={open} onClose={close} onFile={choose}
        footer={file && (
          <Actions error={error ? (error === 'picture' ? a.badPicture : t.errors[error]) : undefined}>
            <Button type="button" disabled={busy} onClick={() => choose(undefined)}>{t.cancel}</Button>
            <Button variant="primary" type="button" disabled={busy || !area} onClick={save}>{t.save}</Button>
          </Actions>
        )}>
        {file && (
          <>
            <div ref={box} className="relative min-h-40 flex-1 overflow-hidden rounded-3xl bg-slate-900">
              <Cropper image={file.url} crop={crop} zoom={zoom} aspect={aspect} minZoom={0.2} maxZoom={5} restrictPosition={false}
                disableAutomaticStylesInjection onCropChange={setCrop} onZoomChange={setZoom} onCropComplete={(_, pixels) => setArea(pixels)}
                objectFit={fit} onMediaLoaded={(m) => setFit(m.naturalWidth / m.naturalHeight > box.current!.clientWidth / box.current!.clientHeight ? 'horizontal-cover' : 'vertical-cover')} />
            </div>
            <label className="flex items-center gap-2 text-sm">
              {a.zoom}
              <input type="range" className="flex-1" min={0.2} max={5} step={0.01} value={zoom} onChange={(e) => setZoom(Number(e.target.value))} />
            </label>
            {aspects.length > 1 && (
              <div className="flex flex-wrap items-center gap-2 text-sm">
                {a.frame}
                <Segmented label={a.frame} value={String(aspect)} options={aspects.map((x) => [String(x), `${x}:1`])} onChange={(x) => setAspect(Number(x))} />
              </div>
            )}
          </>
        )}
      </FileDialog>
  )
  if (bare) return dialog
  return (
    <fieldset className="flex min-w-0 flex-col gap-2 rounded-xl border border-slate-200 p-3">
      <legend className="px-1 font-medium">{label}</legend>
      {version && <img src={imageUrl(kind, version)} alt={label} className="max-h-24 max-w-full self-start object-contain" />}
      {!open && problem}
      <div className="flex flex-wrap items-center gap-2">
        <Button type="button" onClick={() => { setError(undefined); setAspect(aspects[0]); setOpen(true) }}>{a.choose}</Button>
        {version && <ConfirmButton t={t} label={t.remove} question={a.removeImage} onYes={() => void send(() => request('DELETE', `/api/brand/${kind}`))} />}
      </div>
      {dialog}
    </fieldset>
  )
}
