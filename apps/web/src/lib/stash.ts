export type Purchase = {
  id?: string;
  quantity: number;
  version?: number;
  purchased_at: string;
  buyer_name?: string;
  store_name?: string;
  order_number?: string;
};

export type Item = {
  quantity: number;
  quantity_remaining?: number;
  my_purchase_id?: string;
  purchases?: Purchase[];
  id: string;
  title: string;
  url: string;
  image_url: string;
  price_cents: number | null;
  notes: string;
  tags: string[];
  is_favorite: boolean;
  is_private?: boolean;
  sort_order: number;
  is_purchased: boolean;
  is_purchased_by_me?: boolean;
  buyer_name?: string;
  store_name?: string;
  order_number?: string;
  purchased_at?: string;
};

export type Wishlist = {
  id: string;
  title: string;
  description: string;
  share_slug: string;
  show_purchased_status: boolean;
  reveal_buyer_details: boolean;
};

export type DeletedItem = Pick<Item, 'id' | 'title'> & { deleted_at: string };
export type FullWishlist = Wishlist & { items: Item[]; recently_deleted: DeletedItem[] };
export type SharedWishlist = Pick<Wishlist, 'title' | 'description' | 'show_purchased_status' | 'reveal_buyer_details'> & { items: Item[]; owner_preview?: boolean };
export type Metadata = Pick<Item, 'title' | 'image_url' | 'price_cents'> & { suggested_title?: string; warning?: string };

export class APIError extends Error {
  constructor(public status: number, public code: string, message: string) {
    super(message);
  }
}

export async function api<T>(path: string, method = 'GET', body?: object): Promise<T> {
  const response = await fetch(path, {
    method,
    headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body)
  });
  if (!response.ok) {
    const error = await response.json().catch(() => ({}));
    throw new APIError(response.status, error.code ?? '', error.message ?? 'Something went wrong. Please try again.');
  }
  return response.status === 204 ? undefined as T : await response.json() as T;
}

export function message(error: unknown) {
  return error instanceof APIError ? error.message : 'Couldn’t reach Stash. Please try again.';
}

export function isProductLink(raw: string) {
  try {
    const url = new URL(raw);
    return ['http:', 'https:'].includes(url.protocol) && !!url.hostname;
  } catch {
    return false;
  }
}

const dollars = new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD' });
export function price(cents: number) {
  return dollars.format(cents / 100);
}

export function productDetailsResult(data: Metadata) {
  const found = [data.title && 'name', data.image_url && 'image', data.price_cents !== null && 'price'].filter(Boolean);
  return [found.length ? 'Found product details (' + found.join(', ') + ').' : '', data.warning].filter(Boolean).join(' ');
}

export function ownerPurchaseVisibility(showStatus: boolean, showDetails: boolean) {
  if (!showStatus) return 'The wishlist owner can’t see purchase status or buyer details.';
  if (!showDetails) return 'The wishlist owner can see what’s been purchased. Buyer and order details are hidden.';
  return 'The wishlist owner can see what’s been purchased and any buyer, store, and order details you enter.';
}

export function comparableProductLink(raw: string) {
  if (!isProductLink(raw)) return '';
  const url = new URL(raw);
  url.hash = '';
  for (const key of [...url.searchParams.keys()]) {
    if (key.toLowerCase().startsWith('utm_') || ['fbclid', 'gclid'].includes(key.toLowerCase())) url.searchParams.delete(key);
  }
  url.searchParams.sort();
  return url.hostname + (url.port ? ':' + url.port : '') + url.pathname.replace(/\/$/, '') + url.search;
}
