import axios from 'axios';
import type { TshirtConfig, User, Job, Order, PaymentInfo, Address } from '../types';

const API_BASE = import.meta.env.VITE_API_URL || '/api/v1';

const api = axios.create({
  baseURL: API_BASE,
  timeout: 30000,
  headers: { 'Content-Type': 'application/json' },
});

// Add auth token to requests
api.interceptors.request.use((config) => {
  const token = localStorage.getItem('token');
  if (token) {
    config.headers.Authorization = `Bearer ${token}`;
  }
  return config;
});

// Handle 401 responses
api.interceptors.response.use(
  (response) => response,
  (error) => {
    if (error.response?.status === 401) {
      localStorage.removeItem('token');
      localStorage.removeItem('user');
      window.location.href = '/login';
    }
    return Promise.reject(error);
  }
);

// Auth
export const sendOTP = (phone: string) =>
  api.post<{ message: string; otp?: string }>('/auth/send-otp', { phone });

export const verifyOTP = (phone: string, code: string) =>
  api.post<{ token: string; user: User }>('/auth/verify-otp', { phone, code });

// User
export const getProfile = () => api.get<User>('/user');

export const getCredits = () => api.get<{ credits: number }>('/user/credits');

// Config
export const getTshirtConfig = () => api.get<TshirtConfig>('/config');

// Upload
export const uploadDesign = (file: File) => {
  const formData = new FormData();
  formData.append('design', file);
  return api.post<{ image_url: string; filename: string }>('/upload', formData, {
    headers: { 'Content-Type': 'multipart/form-data' },
    timeout: 60000,
  });
};

// AI Generation
export const generatePreview = (data: {
  tshirt_color: string;
  tshirt_type: string;
  design_image_url: string;
}) => api.post<{ job_id: string; status: string; remaining_credits: number }>('/generate', data);

export const getJob = (id: string) => api.get<Job>(`/job/${id}`);

export const getJobs = () => api.get<{ jobs: Job[] }>('/jobs');

// Orders
export const createOrder = (data: {
  tshirt_color: string;
  tshirt_type: string;
  size: string;
  design_image_url: string;
  preview_image_url: string;
  shipping_address: Address;
}) => api.post<Order>('/order', data);

export const getOrder = (id: string) => api.get<Order>(`/order/${id}`);

export const getOrders = () => api.get<{ orders: Order[] }>('/orders');

// Payments
export const createPayment = (orderId: string) =>
  api.post<PaymentInfo>('/payment/create', { order_id: orderId });

export const verifyPayment = (data: {
  razorpay_order_id: string;
  razorpay_payment_id: string;
  razorpay_signature: string;
}) => api.post('/payment/verify', data);

// Admin
export const adminGetUsers = () => api.get<{ users: User[]; total: number }>('/admin/users');

export const adminGetOrders = (status?: string) =>
  api.get<{ orders: Order[]; total: number }>('/admin/orders', { params: { status } });

export const adminUpdateOrderStatus = (orderId: string, status: string, trackingId?: string) =>
  api.put(`/admin/order/${orderId}/status`, { status, tracking_id: trackingId });

// Chat
export const sendChatMessage = (message: string, designImageUrl?: string) =>
  api.post<{
    response: string;
    tool_result: { tool: string; result: any } | null;
    state: string;
  }>('/chat', { message, design_image_url: designImageUrl });

export const getChatConversation = () =>
  api.get<{ conversation: any }>('/chat/conversation');

export const resetChatConversation = () =>
  api.post('/chat/reset');

export default api;
