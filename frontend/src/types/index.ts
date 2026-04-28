export interface User {
  id: string;
  phone: string;
  credits: number;
  is_admin: boolean;
  created_at: string;
  updated_at: string;
}

export interface Job {
  id: string;
  user_id: string;
  status: 'pending' | 'processing' | 'completed' | 'failed';
  tshirt_color: string;
  tshirt_type: string;
  design_image_url: string;
  result_image_url?: string;
  error_message?: string;
  created_at: string;
  updated_at: string;
}

export interface Order {
  id: string;
  user_id: string;
  tshirt_color: string;
  tshirt_type: string;
  size: string;
  design_image_url: string;
  preview_image_url: string;
  price: number;
  status: 'placed' | 'confirmed' | 'processing' | 'shipped' | 'delivered' | 'cancelled';
  payment_id?: string;
  payment_status: 'pending' | 'paid' | 'failed' | 'refunded';
  shipping_address: Address;
  tracking_id?: string;
  created_at: string;
  updated_at: string;
}

export interface Address {
  name: string;
  line1: string;
  line2?: string;
  city: string;
  state: string;
  pincode: string;
  phone: string;
}

export interface TshirtConfig {
  colors: ColorOption[];
  types: TypeOption[];
  sizes: string[];
  price: number;
  is_available: boolean;
}

export interface ColorOption {
  name: string;
  hex: string;
  enabled: boolean;
}

export interface TypeOption {
  name: string;
  slug: string;
  enabled: boolean;
}

export interface PaymentInfo {
  payment_id: string;
  razorpay_order_id: string;
  razorpay_key_id: string;
  amount: number;
  currency: string;
  order_id: string;
}
