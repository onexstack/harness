import { Button, Result } from 'antd';
import { useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';

export default function NotFoundPage() {
  const navigate = useNavigate();
  const { t } = useTranslation();

  return (
    <Result
      status="404"
      title="404"
      subTitle={t('抱歉，您访问的页面不存在')}
      extra={
        <Button type="primary" onClick={() => navigate('/home')}>
          {t('返回首页')}
        </Button>
      }
    />
  );
}
