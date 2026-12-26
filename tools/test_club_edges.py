"""主城宽屏拼接回归；坐标与 1150×910 主城画板一致。"""
import unittest
from PIL import Image
from home_art import ASSETS


class CityEdges(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.top = Image.open(ASSETS / 'city_header.png').convert('RGBA')
        cls.city = Image.open(ASSETS / 'city_wide.png').convert('RGB').resize((2290,595))

    def sample(self,x,y):
        return self.city.getpixel((570+x,y-75))

    def test_portrait(self):
        # 头像框外应是连续金属栏；栏下的外侧不应再带旧头像白底。
        self.assertEqual(self.top.getpixel((82,94)),self.top.getpixel((56,94)))
        self.assertEqual(self.top.getpixel((84,182))[3],0)

    def test_mail(self):
        # 邮件图标的两边不应有黑色计数条或半枚旧信封。
        self.assertEqual(self.top.getpixel((2279,113)),self.top.getpixel((2110,113)))
        self.assertGreater(self.top.getpixel((2230,80))[0],130)

    def test_neighbor_button(self):
        # 卡片计数旁的加号右半边也应保留饱和绿色。
        r,g,b,_=self.top.getpixel((2020,62))
        self.assertGreater(g-r,70)

    def test_store(self):
        # 玻璃拱顶左端暖色，仓库左边整块蓝色外墙不可被楼群覆盖。
        r,g,b=self.sample(94,343)
        self.assertGreater(r,b+35)
        for y in [437,467,491]:
            r,g,b=self.sample(85,y)
            self.assertGreater(b,r+20)

    def test_lab(self):
        # 研究所右侧边缘是浅色路缘，不是树或邻楼。
        for x,y in [(1045,410),(1065,400)]:
            self.assertGreater(min(self.sample(x,y)),85)

    def test_hall(self):
        # 保留会所右侧屋面及一扇金色窗户。
        r,g,b=self.sample(1050,576)
        self.assertGreater(b,g+40)
        r,g,b=self.sample(1053,624)
        self.assertGreater(r,b+35)


if __name__=='__main__':
    unittest.main()
