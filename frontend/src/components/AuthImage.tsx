import { useEffect, useState } from 'react';
import { getAccessToken } from '../api/client';

interface AuthImageProps {
  src: string;
  alt: string;
  className?: string;
}

export function AuthImage({ src, alt, className }: AuthImageProps) {
  const isLocalMedia = src.startsWith('/api/media/');
  const [resolvedSrc, setResolvedSrc] = useState<string | null>(isLocalMedia ? null : src);

  useEffect(() => {
    if (!isLocalMedia) {
      setResolvedSrc(src);
      return;
    }

    let revoked = false;
    let objectUrl: string | null = null;
    const token = getAccessToken();

    fetch(src, {
      headers: token ? { Authorization: `Bearer ${token}` } : undefined,
    })
      .then((resp) => (resp.ok ? resp.blob() : null))
      .then((blob) => {
        if (!blob || revoked) return;
        objectUrl = URL.createObjectURL(blob);
        setResolvedSrc(objectUrl);
      })
      .catch(() => {
        if (!revoked) setResolvedSrc(null);
      });

    return () => {
      revoked = true;
      if (objectUrl) URL.revokeObjectURL(objectUrl);
    };
  }, [src, isLocalMedia]);

  if (!resolvedSrc) {
    return <div className={`animate-pulse bg-slate-800 ${className ?? ''}`} />;
  }

  return <img src={resolvedSrc} alt={alt} className={className} loading="lazy" />;
}
