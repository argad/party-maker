import type { PackInfo } from "./types";

export interface CreatedRoom {
  code: string;
  ownerToken: string;
  joinUrl: string;
}

export async function createRoom(): Promise<CreatedRoom> {
  const resp = await fetch("/api/rooms", { method: "POST" });
  if (!resp.ok) throw new Error(await errorText(resp));
  return (await resp.json()) as CreatedRoom;
}

export interface PackReport extends PackInfo {
  themes: number;
  media: number;
}

/**
 * uploadPack льёт файл сырым телом.
 *
 * XMLHttpRequest, а не fetch, ровно из-за прогресса: пак весит десятки-сотни
 * мегабайт, и полоска загрузки здесь не украшение — без неё непонятно, завис
 * браузер или качает.
 */
export function uploadPack(
  code: string,
  file: File,
  onProgress: (fraction: number) => void,
): Promise<PackReport> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("POST", `/api/rooms/${encodeURIComponent(code)}/pack`);
    xhr.responseType = "json";

    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable) onProgress(e.loaded / e.total);
    };

    xhr.onload = () => {
      const body = xhr.response as { error?: string } & PackReport;
      if (xhr.status === 200) {
        onProgress(1);
        resolve(body);
      } else {
        reject(new Error(body?.error ?? `сервер ответил ${xhr.status}`));
      }
    };
    xhr.onerror = () => reject(new Error("не удалось отправить файл"));

    xhr.send(file);
  });
}

async function errorText(resp: Response): Promise<string> {
  try {
    const body = (await resp.json()) as { error?: string };
    if (body.error) return body.error;
  } catch {
    // Ответ не JSON — покажем хотя бы код.
  }
  return `сервер ответил ${resp.status}`;
}
