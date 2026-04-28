import { useStore } from '../store/useStore';
import { User, CreditCard, LogOut, Sparkles } from 'lucide-react';
import { useNavigate } from 'react-router-dom';

export default function ProfilePage() {
  const { user, logout } = useStore();
  const navigate = useNavigate();

  const handleLogout = () => {
    logout();
    navigate('/login');
  };

  return (
    <div className="max-w-md mx-auto">
      <h1 className="text-2xl font-bold text-gray-900 mb-6">Profile</h1>

      <div className="card mb-4">
        <div className="flex items-center gap-4 mb-4">
          <div className="w-14 h-14 bg-primary-100 rounded-full flex items-center justify-center">
            <User className="w-7 h-7 text-primary-600" />
          </div>
          <div>
            <p className="font-semibold text-gray-900">{user?.phone}</p>
            <p className="text-sm text-gray-500">
              Member since {user?.created_at ? new Date(user.created_at).toLocaleDateString('en-IN') : 'N/A'}
            </p>
          </div>
        </div>
      </div>

      <div className="card mb-4">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-3">
            <Sparkles className="w-5 h-5 text-amber-500" />
            <div>
              <p className="font-medium text-gray-900">AI Credits</p>
              <p className="text-sm text-gray-500">Used for generating previews</p>
            </div>
          </div>
          <span className="text-2xl font-bold text-primary-600">{user?.credits ?? 0}</span>
        </div>
      </div>

      <div className="card mb-4">
        <button
          onClick={() => navigate('/orders')}
          className="w-full flex items-center gap-3 py-2 text-left"
        >
          <CreditCard className="w-5 h-5 text-gray-400" />
          <span className="font-medium text-gray-700">My Orders</span>
        </button>
      </div>

      <button
        onClick={handleLogout}
        className="btn-danger w-full flex items-center justify-center gap-2"
      >
        <LogOut className="w-4 h-4" />
        Logout
      </button>
    </div>
  );
}
