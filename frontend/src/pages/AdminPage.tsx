import { useState, useEffect } from 'react';
import { Loader2, Users, Package, RefreshCw } from 'lucide-react';
import toast from 'react-hot-toast';
import { adminGetUsers, adminGetOrders, adminUpdateOrderStatus } from '../services/api';
import type { User, Order } from '../types';

const statusColors: Record<string, string> = {
  placed: 'bg-yellow-100 text-yellow-800',
  confirmed: 'bg-blue-100 text-blue-800',
  processing: 'bg-purple-100 text-purple-800',
  shipped: 'bg-indigo-100 text-indigo-800',
  delivered: 'bg-green-100 text-green-800',
  cancelled: 'bg-red-100 text-red-800',
};

export default function AdminPage() {
  const [tab, setTab] = useState<'orders' | 'users'>('orders');
  const [orders, setOrders] = useState<Order[]>([]);
  const [users, setUsers] = useState<User[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    loadData();
  }, [tab]);

  const loadData = async () => {
    setLoading(true);
    try {
      if (tab === 'orders') {
        const res = await adminGetOrders();
        setOrders(res.data.orders || []);
      } else {
        const res = await adminGetUsers();
        setUsers(res.data.users || []);
      }
    } catch (err) {
      toast.error('Failed to load data');
    } finally {
      setLoading(false);
    }
  };

  const updateStatus = async (orderId: string, status: string) => {
    try {
      await adminUpdateOrderStatus(orderId, status);
      toast.success('Status updated');
      loadData();
    } catch (err) {
      toast.error('Failed to update');
    }
  };

  return (
    <div className="max-w-4xl mx-auto">
      <div className="flex items-center justify-between mb-6">
        <h1 className="text-2xl font-bold text-gray-900">Admin Panel</h1>
        <button onClick={loadData} className="btn-secondary flex items-center gap-1 !px-3 !py-2">
          <RefreshCw className="w-4 h-4" /> Refresh
        </button>
      </div>

      {/* Tabs */}
      <div className="flex gap-2 mb-6">
        <button
          onClick={() => setTab('orders')}
          className={`px-4 py-2 rounded-lg font-medium text-sm flex items-center gap-2 ${
            tab === 'orders' ? 'bg-primary-600 text-white' : 'bg-white text-gray-600 border'
          }`}
        >
          <Package className="w-4 h-4" /> Orders
        </button>
        <button
          onClick={() => setTab('users')}
          className={`px-4 py-2 rounded-lg font-medium text-sm flex items-center gap-2 ${
            tab === 'users' ? 'bg-primary-600 text-white' : 'bg-white text-gray-600 border'
          }`}
        >
          <Users className="w-4 h-4" /> Users
        </button>
      </div>

      {loading ? (
        <div className="flex justify-center py-20">
          <Loader2 className="w-8 h-8 animate-spin text-primary-600" />
        </div>
      ) : tab === 'orders' ? (
        <div className="space-y-3">
          {orders.map((order) => (
            <div key={order.id} className="card">
              <div className="flex items-start justify-between gap-4">
                <div className="flex-1">
                  <p className="font-medium text-gray-900 text-sm">
                    Order #{order.id.slice(0, 8)}
                  </p>
                  <p className="text-sm text-gray-500 mt-1">
                    {order.tshirt_color} {order.tshirt_type} — {order.size} — ₹{(order.price / 100).toFixed(0)}
                  </p>
                  <p className="text-xs text-gray-400 mt-1">
                    {order.shipping_address.name}, {order.shipping_address.city}
                  </p>
                  <span className={`inline-block mt-2 px-2 py-0.5 rounded-full text-xs font-medium ${statusColors[order.status]}`}>
                    {order.status}
                  </span>
                </div>
                <select
                  value={order.status}
                  onChange={(e) => updateStatus(order.id, e.target.value)}
                  className="input-field !w-auto !py-1.5 text-sm"
                >
                  <option value="placed">Placed</option>
                  <option value="confirmed">Confirmed</option>
                  <option value="processing">Processing</option>
                  <option value="shipped">Shipped</option>
                  <option value="delivered">Delivered</option>
                  <option value="cancelled">Cancelled</option>
                </select>
              </div>
            </div>
          ))}
          {orders.length === 0 && (
            <p className="text-center text-gray-500 py-10">No orders found</p>
          )}
        </div>
      ) : (
        <div className="card overflow-x-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b">
                <th className="text-left py-2 font-medium text-gray-500">Phone</th>
                <th className="text-left py-2 font-medium text-gray-500">Credits</th>
                <th className="text-left py-2 font-medium text-gray-500">Admin</th>
                <th className="text-left py-2 font-medium text-gray-500">Joined</th>
              </tr>
            </thead>
            <tbody>
              {users.map((u) => (
                <tr key={u.id} className="border-b last:border-0">
                  <td className="py-2 text-gray-900">{u.phone}</td>
                  <td className="py-2">{u.credits}</td>
                  <td className="py-2">{u.is_admin ? '✅' : '—'}</td>
                  <td className="py-2 text-gray-500">{new Date(u.created_at).toLocaleDateString('en-IN')}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
