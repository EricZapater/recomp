export interface CompressImageOptions {
  maxDimension?: number;
  quality?: number;
}

interface DecodedImage {
  width: number;
  height: number;
  draw: (ctx: CanvasRenderingContext2D, targetWidth: number, targetHeight: number) => void;
  cleanup: () => void;
}

const DEFAULT_MAX_DIMENSION = 1024;
const DEFAULT_JPEG_QUALITY = 0.82;
const SKIP_REENCODE_MAX_BYTES = 350 * 1024;

function isHeicLike(file: File): boolean {
  return (
    /\.(heic|heif)$/i.test(file.name) ||
    file.type === 'image/heic' ||
    file.type === 'image/heif'
  );
}

async function decodeWithBitmap(file: File): Promise<DecodedImage> {
  if (typeof createImageBitmap !== 'function') {
    throw new Error('createImageBitmap not supported');
  }
  const bitmap = await createImageBitmap(file);
  return {
    width: bitmap.width,
    height: bitmap.height,
    draw: (ctx, targetWidth, targetHeight) => {
      ctx.drawImage(bitmap, 0, 0, targetWidth, targetHeight);
    },
    cleanup: () => {
      bitmap.close();
    },
  };
}

function decodeWithImageElement(file: File): Promise<DecodedImage> {
  return new Promise((resolve, reject) => {
    const objectUrl = URL.createObjectURL(file);
    const img = new Image();

    img.onload = async () => {
      try {
        if (typeof img.decode === 'function') {
          await img.decode().catch(() => {});
        }
        const width = img.naturalWidth || img.width;
        const height = img.naturalHeight || img.height;
        if (width <= 0 || height <= 0) {
          URL.revokeObjectURL(objectUrl);
          reject(new Error('Invalid image dimensions'));
          return;
        }
        resolve({
          width,
          height,
          draw: (ctx, targetWidth, targetHeight) => {
            ctx.drawImage(img, 0, 0, targetWidth, targetHeight);
          },
          cleanup: () => {
            URL.revokeObjectURL(objectUrl);
          },
        });
      } catch (err) {
        URL.revokeObjectURL(objectUrl);
        reject(err);
      }
    };

    img.onerror = () => {
      URL.revokeObjectURL(objectUrl);
      reject(new Error('Failed to load image'));
    };

    img.src = objectUrl;
  });
}

async function decodeImage(file: File): Promise<DecodedImage> {
  try {
    return await decodeWithBitmap(file);
  } catch {
    return await decodeWithImageElement(file);
  }
}

function canvasToJpegBlob(canvas: HTMLCanvasElement, quality: number): Promise<Blob | null> {
  return new Promise((resolve) => {
    canvas.toBlob((blob) => resolve(blob), 'image/jpeg', quality);
  });
}

/**
 * Downscales and re-encodes an image to JPEG (max 1024px, quality 0.82) on the client
 * to reduce memory usage and upload size on mobile devices.
 */
export async function compressImageForUpload(
  file: File,
  options: CompressImageOptions = {},
): Promise<File> {
  const maxDimension = options.maxDimension ?? DEFAULT_MAX_DIMENSION;
  const quality = options.quality ?? DEFAULT_JPEG_QUALITY;

  let decoded: DecodedImage;
  try {
    decoded = await decodeImage(file);
  } catch {
    if (isHeicLike(file)) {
      throw new Error(
        'Format HEIC/HEIF no suportat per aquest navegador. Converteix la foto a JPEG o tria una altra imatge.',
      );
    }
    return file;
  }

  const canvas = document.createElement('canvas');
  try {
    const longest = Math.max(decoded.width, decoded.height);
    if (longest <= 0) {
      return file;
    }

    if (
      longest <= maxDimension &&
      file.type === 'image/jpeg' &&
      file.size <= SKIP_REENCODE_MAX_BYTES
    ) {
      return file;
    }

    const scale = longest > maxDimension ? maxDimension / longest : 1;
    const targetWidth = Math.max(1, Math.round(decoded.width * scale));
    const targetHeight = Math.max(1, Math.round(decoded.height * scale));

    canvas.width = targetWidth;
    canvas.height = targetHeight;

    const ctx = canvas.getContext('2d');
    if (!ctx) {
      return file;
    }

    ctx.fillStyle = '#ffffff';
    ctx.fillRect(0, 0, targetWidth, targetHeight);
    ctx.imageSmoothingEnabled = true;
    ctx.imageSmoothingQuality = 'high';
    decoded.draw(ctx, targetWidth, targetHeight);

    const blob = await canvasToJpegBlob(canvas, quality);
    if (!blob) {
      return file;
    }

    const baseName = file.name.replace(/\.[^.]+$/, '') || 'photo';
    return new File([blob], `${baseName}.jpg`, {
      type: 'image/jpeg',
      lastModified: Date.now(),
    });
  } finally {
    decoded.cleanup();
    canvas.width = 0;
    canvas.height = 0;
  }
}

/** Formats a byte count as KB or MB for compact UI badges. */
export function formatFileSize(bytes: number): string {
  if (bytes < 1024 * 1024) {
    return `${Math.max(1, Math.round(bytes / 1024))} KB`;
  }
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}
