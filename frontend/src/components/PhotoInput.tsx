import { useEffect, useId, useRef, useState, type ChangeEvent } from 'react';
import { Camera, ImagePlus, X } from 'lucide-react';
import { compressImageForUpload, formatFileSize } from '../utils/image';

export interface PhotoInputProps {
  label: string;
  file: File | null;
  onChange: (file: File | null) => void;
  onProcessingChange?: (processing: boolean) => void;
  disabled?: boolean;
  capture?: 'environment' | 'user';
  previewClassName?: string;
}

/**
 * Dual-button image picker offering both direct camera capture and gallery upload,
 * optimizing selected photos client-side before handing them to parent forms.
 */
export function PhotoInput({
  label,
  file,
  onChange,
  onProcessingChange,
  disabled = false,
  capture = 'environment',
  previewClassName,
}: PhotoInputProps) {
  const labelId = useId();
  const cameraInputRef = useRef<HTMLInputElement | null>(null);
  const galleryInputRef = useRef<HTMLInputElement | null>(null);
  const requestIdRef = useRef(0);
  const mountedRef = useRef(true);

  const [previewUrl, setPreviewUrl] = useState<string | null>(null);
  const [processing, setProcessing] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  useEffect(() => {
    if (!file) {
      setPreviewUrl(null);
      return;
    }
    const url = URL.createObjectURL(file);
    setPreviewUrl(url);
    return () => {
      URL.revokeObjectURL(url);
    };
  }, [file]);

  const handleFileSelected = async (e: ChangeEvent<HTMLInputElement>) => {
    const selected = e.target.files?.[0] ?? null;
    e.target.value = '';
    if (!selected) return;

    const reqId = ++requestIdRef.current;
    setError(null);
    setProcessing(true);
    onProcessingChange?.(true);

    try {
      const compressed = await compressImageForUpload(selected);
      if (!mountedRef.current || reqId !== requestIdRef.current) return;
      onChange(compressed);
    } catch (err) {
      if (!mountedRef.current || reqId !== requestIdRef.current) return;
      setError(err instanceof Error ? err.message : "No s'ha pogut processar la imatge");
      onChange(null);
    } finally {
      if (mountedRef.current && reqId === requestIdRef.current) {
        setProcessing(false);
        onProcessingChange?.(false);
      }
    }
  };

  const handleClear = () => {
    requestIdRef.current += 1;
    setError(null);
    onChange(null);
  };

  return (
    <div>
      <span id={labelId} className="mb-1.5 block text-xs text-slate-400">
        {label}
      </span>

      <input
        ref={cameraInputRef}
        type="file"
        accept="image/*"
        capture={capture}
        tabIndex={-1}
        aria-hidden="true"
        className="sr-only"
        onChange={handleFileSelected}
      />
      <input
        ref={galleryInputRef}
        type="file"
        accept="image/*"
        tabIndex={-1}
        aria-hidden="true"
        className="sr-only"
        onChange={handleFileSelected}
      />

      <div className="grid grid-cols-2 gap-2" role="group" aria-labelledby={labelId}>
        <button
          type="button"
          disabled={disabled || processing}
          onClick={() => cameraInputRef.current?.click()}
          className="flex min-h-[44px] items-center justify-center gap-1.5 rounded-xl border border-slate-700 bg-slate-800/80 px-3 text-xs font-semibold text-slate-100 transition hover:bg-slate-700 disabled:opacity-50"
        >
          <Camera className="h-4 w-4 shrink-0" aria-hidden="true" />
          <span>Fer foto</span>
        </button>

        <button
          type="button"
          disabled={disabled || processing}
          onClick={() => galleryInputRef.current?.click()}
          className="flex min-h-[44px] items-center justify-center gap-1.5 rounded-xl border border-slate-700 bg-slate-800/80 px-3 text-xs font-semibold text-slate-100 transition hover:bg-slate-700 disabled:opacity-50"
        >
          <ImagePlus className="h-4 w-4 shrink-0" aria-hidden="true" />
          <span>Galeria</span>
        </button>
      </div>

      {processing && (
        <p className="mt-1.5 text-xs text-emerald-300" role="status">
          Optimitzant imatge...
        </p>
      )}

      {error && (
        <p
          className="mt-1.5 rounded-lg border border-rose-500/40 bg-rose-500/10 px-2.5 py-1.5 text-xs text-rose-200"
          role="alert"
        >
          {error}
        </p>
      )}

      {file && previewUrl && (
        <div className="relative mt-2 overflow-hidden rounded-xl border border-slate-800 bg-slate-950/70">
          <img
            src={previewUrl}
            alt={`Previsualització: ${label}`}
            className={`w-full object-cover ${previewClassName ?? 'max-h-48'}`}
          />
          <span className="absolute bottom-2 left-2 rounded-md bg-slate-950/80 px-2 py-0.5 text-[10px] font-medium tabular-nums text-slate-200 backdrop-blur-sm">
            {formatFileSize(file.size)}
          </span>
          <button
            type="button"
            onClick={handleClear}
            disabled={disabled || processing}
            aria-label={`Treure ${label}`}
            className="absolute right-2 top-2 flex h-7 w-7 items-center justify-center rounded-full bg-slate-950/80 text-slate-200 backdrop-blur-sm transition hover:bg-rose-500/80 hover:text-white disabled:opacity-50"
          >
            <X className="h-3.5 w-3.5" aria-hidden="true" />
          </button>
        </div>
      )}
    </div>
  );
}
