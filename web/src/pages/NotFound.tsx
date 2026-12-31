import React from 'react';
import { Button, Result, Space } from 'antd';
import { HomeOutlined, SearchOutlined, SmileOutlined } from '@ant-design/icons';
import { useLocation, useNavigate } from 'react-router-dom';
import styles from './NotFound.module.css';

const NotFound: React.FC = () => {
  const location = useLocation();
  const navigate = useNavigate();

  return (
    <div className={styles.notFoundContainer}>
      <Result
        status="404"
        title="صفحه یافت نشد"
        subTitle="صفحه‌ای که به دنبال آن هستید وجود ندارد یا منتقل شده است."
        extra={
          <Space>
            <Button type="primary" icon={<HomeOutlined />} onClick={() => navigate('/')}>
              بازگشت به خانه
            </Button>
            <Button icon={<SearchOutlined />} onClick={() => window.history.back()}>
              برگشت
            </Button>
          </Space>
        }
        style={{ textAlign: 'center', padding: '60px 24px' }}
      >
        <div className={styles.extraInfo}>
          <SmileOutlined style={{ fontSize: 48, color: '#d9d9d9', marginBottom: 16 }} />
          <p style={{ color: '#8c8c8c', margin: 0 }}>
            <span>مسیر درخواستی: </span>
            <code style={{ background: '#f5f5f5', padding: '2px 6px', borderRadius: 4 }}>{location.pathname}</code>
          </p>
          <p style={{ color: '#bfbfbf', margin: '8px 0 0', fontSize: 12 }}>
            اگر فکر می‌کنید این اشتباه است، با پشتیبانی تماس بگیرید.
          </p>
        </div>
      </Result>
    </div>
  );
};

export default NotFound;
